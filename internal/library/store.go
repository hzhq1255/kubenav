package library

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hzhq1255/kubenav/internal/catalog"
	_ "modernc.org/sqlite"
)

type Change struct {
	Entry  catalog.Entry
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
func NewRefreshChange(current catalog.Entry, diskDigest string, data []byte) Change {
	prior := &refreshPrecondition{id: current.ID, catalogDigest: current.Digest, diskDigest: diskDigest}
	current.ReplaceConfig(Digest(data))
	return Change{Entry: current, Data: data, refresh: prior}
}

type Store struct {
	Root            string
	MigrationBackup func(SnapshotReader, RestoreStage, string) error
}

// Session 仅在 With 回调期间有效，且必须串行使用。
type Session struct {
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
	schemaVersion  = 3
	sessionsDDL    = `CREATE TABLE sessions (
		id TEXT PRIMARY KEY NOT NULL,
		scope TEXT NOT NULL CHECK(scope IN ('session', 'run')),
		entry_id TEXT NOT NULL,
		path TEXT NOT NULL,
		dir_key TEXT NOT NULL,
		file_key TEXT NOT NULL,
		next_key TEXT NOT NULL DEFAULT '',
		digest TEXT NOT NULL,
		next_entry TEXT NOT NULL DEFAULT '',
		next_digest TEXT NOT NULL DEFAULT '',
		owner INTEGER NOT NULL,
		owner_start TEXT NOT NULL,
		waiter_start TEXT NOT NULL,
		waiter INTEGER NOT NULL
	) STRICT`
	applicationID   = 0x4b535743
	probeTimeFormat = time.RFC3339Nano
	entryColumns    = "id, digest, context, name, group_name, description, tags, source_kind, source_locator, source_path, probe_time, probe_status, probe_version"
	entriesPrefix   = `CREATE TABLE entries (
		id TEXT PRIMARY KEY NOT NULL,
		digest TEXT NOT NULL,
		context TEXT NOT NULL,
		name TEXT NOT NULL,
		group_name TEXT NOT NULL,
		description TEXT NOT NULL,
		tags TEXT NOT NULL,
		source_kind TEXT NOT NULL,
		source_locator TEXT NOT NULL,
		source_path TEXT NOT NULL,
		probe_time TEXT NOT NULL,
		probe_status TEXT NOT NULL,
		probe_version TEXT NOT NULL`
	legacyEntriesDDL = entriesPrefix + `
	) STRICT`
	entriesDDL = entriesPrefix + `,
		probe_success INTEGER CHECK(probe_success IN (0, 1))
	) STRICT`
	stateDDL = `CREATE TABLE storage_state (
		singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
		token TEXT NOT NULL
	) STRICT`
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
	if !catalog.ValidID(id) {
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

func (s Store) With(fn func(*Session) error) error {
	return s.withLock(func(s Store) error { return s.lockedSession(openNormal, fn) })
}

type openMode int

const (
	openNormal openMode = iota
	openPreview
	openRepair
)

// lockedSession 要求调用方已持有库锁；预检不恢复事务或升级。
func (s Store) lockedSession(mode openMode, fn func(*Session) error) error {
	tx := &Session{store: s, version: schemaVersion}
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

func (tx *Session) open(openAs openMode) error {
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

func (tx *Session) initialize() error {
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

// 快照和活动库可能使用相同的 user_version，必须独立指定会话表和探测列。
type dbLayout struct {
	version         int
	sessions, probe bool
}

func activeLayout(version int) dbLayout {
	return dbLayout{version: version, sessions: version >= 2, probe: version >= 3}
}

func (format SnapshotFormat) layout() (dbLayout, error) {
	switch format {
	case SnapshotLegacy:
		return dbLayout{version: 1}, nil
	case SnapshotProbe:
		return dbLayout{version: 2, probe: true}, nil
	default:
		return dbLayout{}, errors.New("unsupported snapshot format")
	}
}

func (layout dbLayout) entriesDDL() string {
	if layout.probe {
		return entriesDDL
	}
	return legacyEntriesDDL
}

func (layout dbLayout) columns() string {
	if layout.probe {
		return entryColumns + ", probe_success"
	}
	return entryColumns + ", NULL"
}

func initSchema(db *sql.DB, layout dbLayout) error {
	sqlTx, err := db.Begin()
	if err != nil {
		return err
	}
	defer sqlTx.Rollback()
	for _, stmt := range []string{
		layout.entriesDDL(),
		stateDDL,
		"INSERT INTO storage_state VALUES (1, '')",
		fmt.Sprintf("PRAGMA application_id = %d", applicationID),
		fmt.Sprintf("PRAGMA user_version = %d", layout.version),
	} {
		if _, err := sqlTx.Exec(stmt); err != nil {
			return err
		}
	}
	if layout.sessions {
		if _, err := sqlTx.Exec(sessionsDDL); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}

func checkSchema(db schemaReader) error {
	return validateSchema(db, schemaVersion)
}

func validateSchema(db schemaReader, want int) error {
	return validateLayout(db, activeLayout(want))
}

type schemaReader interface {
	rowQueryer
	QueryRow(string, ...any) *sql.Row
}

func validateLayout(db schemaReader, want dbLayout) error {
	var app, version int
	if err := db.QueryRow("PRAGMA application_id").Scan(&app); err != nil {
		return err
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if app != applicationID || version != want.version || version < 1 || version > schemaVersion {
		return errors.New("unsupported library database format or version")
	}
	type object struct {
		kind, table string
		ddl         sql.NullString
	}
	expected := map[string]object{
		"entries":                    {"table", "entries", sql.NullString{String: want.entriesDDL(), Valid: true}},
		"storage_state":              {"table", "storage_state", sql.NullString{String: stateDDL, Valid: true}},
		"sqlite_autoindex_entries_1": {"index", "entries", sql.NullString{}},
	}
	if want.sessions {
		expected["sessions"] = object{"table", "sessions", sql.NullString{String: sessionsDDL, Valid: true}}
		expected["sqlite_autoindex_sessions_1"] = object{"index", "sessions", sql.NullString{}}
	}
	rows, err := db.Query("SELECT type, name, tbl_name, sql FROM sqlite_schema")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, name, table string
		var ddl sql.NullString
		if err := rows.Scan(&kind, &name, &table, &ddl); err != nil {
			return errors.New("invalid library schema")
		}
		if want, ok := expected[name]; !ok || kind != want.kind || table != want.table || ddl != want.ddl {
			return errors.New("invalid library schema")
		}
		delete(expected, name)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return errors.New("incomplete library schema")
	}
	return nil
}

func (tx *Session) List() ([]catalog.Entry, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	if tx.db == nil {
		return nil, nil
	}
	return listEntries(tx.db, activeLayout(tx.version))
}

func listEntries(db *sql.DB, layout dbLayout) ([]catalog.Entry, error) {
	rows, err := db.Query("SELECT " + layout.columns() + " FROM entries ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []catalog.Entry
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

type rowScanner interface {
	Scan(...any) error
}

func scanEntry(row rowScanner) (catalog.Entry, error) {
	var e catalog.Entry
	var tags, probeTime string
	var outcome any
	if err := row.Scan(&e.ID, &e.Digest, &e.Context, &e.Name, &e.Group, &e.Description, &tags, &e.Source.Kind, &e.Source.Locator, &e.Source.Path, &probeTime, &e.Probe.Status, &e.Probe.Version, &outcome); err != nil {
		return catalog.Entry{}, err
	}
	switch outcome {
	case nil:
		e.Probe.Outcome = catalog.ProbeUnknown
	case int64(0):
		e.Probe.Outcome = catalog.ProbeFailed
	case int64(1):
		e.Probe.Outcome = catalog.ProbePassed
	default:
		return catalog.Entry{}, errors.New("invalid library probe outcome")
	}
	var values []*string
	if err := json.Unmarshal([]byte(tags), &values); err != nil || values == nil || !utf8.ValidString(tags) {
		return catalog.Entry{}, errors.New("invalid library tags")
	}
	for _, value := range values {
		if value == nil {
			return catalog.Entry{}, errors.New("invalid library tag")
		}
		e.Tags = append(e.Tags, *value)
	}
	if probeTime != "" {
		t, err := time.Parse(probeTimeFormat, probeTime)
		if err != nil || t.IsZero() || t.UTC().Format(probeTimeFormat) != probeTime {
			return catalog.Entry{}, errors.New("invalid library probe time")
		}
		e.Probe.Time = t
	}
	return e, e.Validate()
}

// ReadCurrent 读取条目的当前文件，不校验目录摘要。接管和修复须单独校验内容。
func (tx *Session) ReadCurrent(e catalog.Entry) ([]byte, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	path := tx.store.Path(e.ID)
	if path == "" || !catalog.ValidID(e.ID) {
		return nil, errors.New("invalid entry ID")
	}
	if tx.db == nil {
		return nil, errors.New("library does not exist")
	}
	return readPrivateConfig(path)
}

func (tx *Session) Read(e catalog.Entry) ([]byte, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	path := tx.store.Path(e.ID)
	if path == "" || !catalog.ValidDigest(e.Digest) {
		return nil, errors.New("invalid entry ID or digest")
	}
	if tx.db == nil {
		return nil, errors.New("library does not exist")
	}
	return readConfig(path, e.Digest)
}

func readConfig(path, digest string) ([]byte, error) {
	data, err := readPrivateConfig(path)
	if err != nil {
		return nil, err
	}
	if Digest(data) != digest {
		return nil, errors.New("managed config digest mismatch")
	}
	return data, nil
}

func readPrivateConfig(path string) ([]byte, error) {
	file, err := os.OpenFile(path, syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := checkOpenPrivateFile(file); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigBytes {
		return nil, errors.New("managed config exceeds 16 MiB")
	}
	return data, nil
}

func (tx *Session) Snapshot(path string, format SnapshotFormat) error {
	entries, err := tx.List()
	if err != nil {
		return err
	}
	return snapshotEntries(path, entries, format)
}

func snapshotEntries(path string, entries []catalog.Entry, format SnapshotFormat) error {
	layout, err := format.layout()
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("snapshot path is empty")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := createPrivateFile(path, nil); err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(path)
		}
	}()
	if err := writeSnapshot(path, entries, layout); err != nil {
		return err
	}
	if err := syncPath(path); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(path)); err != nil {
		return err
	}
	ok = true
	return nil
}

func ReadSnapshot(path string, format SnapshotFormat) ([]catalog.Entry, error) {
	layout, err := format.layout()
	if err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("snapshot must be a regular file")
	}
	db, err := openDB(path, "ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := validateLayout(db, layout); err != nil {
		return nil, err
	}
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return nil, errors.New("invalid library snapshot integrity")
	}
	if _, err := databaseToken(db); err != nil {
		return nil, err
	}
	return listEntries(db, layout)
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

func privateFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode() != 0600 {
		return errors.New("library file must be regular and mode 0600")
	}
	return nil
}

func checkOpenPrivateFile(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Mode() != 0600 {
		return errors.New("library file must be regular and mode 0600")
	}
	return nil
}

func privateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode() != os.ModeDir|0700 {
		return errors.New("library directory must be a real directory and mode 0700")
	}
	return nil
}

func makePrivateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return privateDir(path)
}

func makeParents(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := makeParents(filepath.Dir(path)); err != nil {
		return err
	}
	if err := makePrivateDir(path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func createPrivateFile(path string, contents []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err = file.Chmod(0600); err == nil {
		if _, err = file.Write(contents); err == nil {
			err = file.Sync()
		}
	}
	if err := errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func syncPath(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

func syncDir(path string) error {
	return syncPath(path)
}

func removeFile(path string) error {
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
