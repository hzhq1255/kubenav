package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	_ "modernc.org/sqlite"
)

type Change struct {
	Entry  model.Entry
	Data   []byte
	Delete bool
	// Adopt 只更新目录记录中的摘要，用于接管磁盘上的当前配置；不重写文件。
	Adopt   bool
	refresh *refreshPrecondition
}

type refreshPrecondition struct {
	id, catalogDigest, diskDigest string
}

// NewRefreshChange 用于已校验当前受管配置的刷新。目录和磁盘的旧摘要分别复核，
// 使合法的外部修改和来源刷新只需一次提交，失败时保留原有差异。
func NewRefreshChange(current model.Entry, diskDigest string, data []byte) Change {
	prior := &refreshPrecondition{id: current.ID, catalogDigest: current.Digest, diskDigest: diskDigest}
	current.ReplaceConfig(Digest(data))
	return Change{Entry: current, Data: data, refresh: prior}
}

type Store struct {
	Root            string
	MigrationBackup func(SnapshotReader, RestoreStage, string) error
}

// session 仅在 withSession 回调期间有效，且必须串行使用。
type session struct {
	store   Store
	db      *sql.DB
	err     error
	version int
}

// SettingsFilename 是默认配置库目录中为用户偏好保留的文件名。
const SettingsFilename = "config.json"

const (
	dbName         = "kswitch.db"
	configDir      = "configs"
	configSuffix   = ".yaml"
	maxConfigBytes = 16 << 20
)

func New(root string) (Store, error) {
	if root == "" {
		return Store{}, errors.New("library root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return Store{}, err
	}
	parent := filepath.Dir(abs)
	if abs == parent {
		return Store{}, errors.New("filesystem root cannot be the library")
	}
	// 先解析已有父目录，再确定锁文件路径。配置库目录本身不能是软链接。
	for candidate := parent; ; candidate = filepath.Dir(candidate) {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err == nil {
			suffix, err := filepath.Rel(candidate, abs)
			if err != nil {
				return Store{}, err
			}
			return Store{Root: filepath.Join(resolved, suffix)}, nil
		}
		if !errors.Is(err, os.ErrNotExist) || candidate == filepath.Dir(candidate) {
			return Store{}, err
		}
	}
}

func (s Store) Path(id string) string {
	if !model.ValidID(id) {
		return ""
	}
	return filepath.Join(s.Root, configDir, id+configSuffix)
}

func (s Store) RootPath() string { return s.Root }

// IDForPath 从已解析的绝对路径识别受管条目，不读取文件。
func (s Store) IDForPath(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	id, ok := strings.CutSuffix(filepath.Base(path), configSuffix)
	if !ok || s.Path(id) != path {
		return ""
	}
	return id
}

// WithLock 持有库锁但不打开数据库，供与库目录发布互斥的操作使用。
func (s Store) WithLock(fn func() error) error {
	return s.withLock(func(Store) error { return fn() })
}

func (s Store) withLock(fn func(Store) error) error {
	backup := s.MigrationBackup
	s, err := New(s.Root)
	if err != nil {
		return err
	}
	s.MigrationBackup = backup
	parent := filepath.Dir(s.Root)
	if err := makeParents(parent); err != nil {
		return err
	}
	return Lock(s.Root+".lock", func() error { return fn(s) })
}

func (s Store) withSession(fn func(*session) error) error {
	return s.withLock(func(s Store) error { return s.lockedSession(openNormal, fn) })
}

type openMode int

const (
	openNormal openMode = iota
	openPreview
	openRepair
)

// lockedSession 要求调用方已持有库锁；预检不恢复事务或升级。
func (s Store) lockedSession(mode openMode, fn func(*session) error) error {
	tx := &session{store: s, version: schemaVersion}
	defer func() {
		tx.err = errors.New("library session is closed")
		if tx.db != nil {
			_ = tx.db.Close()
		}
	}()
	if err := tx.open(mode); err != nil {
		return err
	}
	return fn(tx)
}

// Lock 在 fn 执行期间持有排他建议锁。锁文件会保留，让等待者和后续调用始终锁定同一个 inode。
func Lock(path string, fn func() error) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := checkOpenPrivateFile(file); err != nil {
		return fmt.Errorf("invalid lock file: %w", err)
	}
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		break
	}
	return fn()
}

func (tx *session) open(openAs openMode) error {
	if err := privateDir(tx.store.Root); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	path := filepath.Join(tx.store.Root, dbName)
	if err := privateFile(path); errors.Is(err, os.ErrNotExist) {
		for _, name := range []string{transactionDir, retiredDir} {
			if _, err := os.Lstat(filepath.Join(tx.store.Root, name)); !errors.Is(err, os.ErrNotExist) {
				if err != nil {
					return err
				}
				return errors.New("library database is missing with a pending transaction")
			}
		}
		configs := filepath.Join(tx.store.Root, configDir)
		if err := privateDir(configs); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		files, err := os.ReadDir(configs)
		if err != nil {
			return err
		}
		if len(files) != 0 {
			return errors.New("library database is missing with existing configs")
		}
		return nil
	} else if err != nil {
		return err
	}
	if err := privateDir(filepath.Join(tx.store.Root, configDir)); err != nil {
		return err
	}
	mode := "rw"
	if openAs == openPreview {
		if _, err := os.Lstat(path + "-journal"); !errors.Is(err, os.ErrNotExist) {
			return errors.New("library needs recovery")
		}
		mode = "ro"
	}
	db, err := openDB(path, mode)
	if err != nil {
		return err
	}
	tx.db = db
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if err := validateSchema(db, version); err != nil {
		return err
	}
	tx.version = version
	if openAs == openPreview {
		return nil
	}
	if _, err = tx.recover(""); err != nil {
		return err
	}
	// 损坏的原件无法通过迁移备份校验。仅修复在原版本内完成，下次普通打开仍须迁移。
	if version < schemaVersion {
		if openAs == openRepair {
			return tx.checkLegacyIntegrity()
		}
		if err := tx.migrate(); err != nil {
			return err
		}
		tx.version = schemaVersion
	}
	return nil
}

func (tx *session) initialize() error {
	root := tx.store.Root
	if err := makePrivateDir(root); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(root)); err != nil {
		return err
	}
	if err := makePrivateDir(filepath.Join(root, configDir)); err != nil {
		return err
	}
	// 在临时位置初始化完整数据库，避免建表过程中崩溃后留下空库或只初始化了一半的库。
	scratch := filepath.Join(root, ".kswitch.db.init")
	for _, path := range []string{scratch, scratch + "-journal"} {
		if err := removeFile(path); err != nil {
			return err
		}
	}
	defer os.Remove(scratch)
	if err := createPrivateFile(scratch, nil); err != nil {
		return err
	}
	db, err := openDB(scratch, "rw")
	if err != nil {
		return err
	}
	initErr := initSchema(db, activeLayout(schemaVersion))
	if err := errors.Join(initErr, db.Close()); err != nil {
		return err
	}
	path := filepath.Join(root, dbName)
	if err := os.Rename(scratch, path); err != nil {
		return err
	}
	if err := syncDir(root); err != nil {
		return err
	}
	tx.db, err = openDB(path, "rw")
	return err
}

func openDB(path, mode string) (*sql.DB, error) {
	dsn := ":memory:"
	if path != "" {
		params := url.Values{"mode": {mode}, "_txlock": {"deferred"}, "_pragma": {"busy_timeout(5000)", "trusted_schema(OFF)"}}
		if mode == "ro" {
			params.Set("immutable", "1")
			params.Add("_pragma", "query_only(1)")
		} else {
			params.Add("_pragma", "journal_mode(DELETE)")
			params.Add("_pragma", "synchronous(EXTRA)")
		}
		u := url.URL{Scheme: "file", Path: path, RawQuery: params.Encode()}
		dsn = u.String()
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA trusted_schema = OFF"); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
