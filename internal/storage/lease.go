package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// Lease 是一次 shell 或 run 在当前库中持有的副本。
type Lease struct {
	ID, Scope, EntryID, Path string
	Owner                    int
	Edited                   bool
}

type Copies interface {
	Transaction
	ReferencesCopy(paths []string) (bool, error)
	CreateCopy(scope, entry string, data []byte) (Lease, error)
	ReadCopy(id, path string) (Lease, []byte, error)
	ReplaceCopy(Lease, []byte) error
	CloseCopy(Lease) error
	SetCopyOwner(Lease, int) error
}

func (s Store) WithCopies(fn func(Copies) error) error {
	return s.withSession(func(tx *session) error { return fn(tx) })
}

func (tx *session) SetCopyOwner(l Lease, pid int) error {
	result, err := tx.db.Exec("UPDATE sessions SET owner=?,owner_start=? WHERE id=? AND path=? AND owner=?", pid, processStart(pid), l.ID, l.Path, l.Owner)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("session owner changed")
	}
	return nil
}

// 反查只用于阻止误写，不授予会话权限。硬链接也属于同一文件，
// 因而不能使用要求单链接的 copyKey 校验。
func (tx *session) ReferencesCopy(paths []string) (bool, error) {
	if tx.db == nil {
		return false, nil
	}
	names := make(map[string]bool)
	var files []os.FileInfo
	for _, p := range paths {
		if p == "" {
			continue
		}
		names[p] = true
		if target, err := filepath.EvalSymlinks(p); err == nil {
			names[target] = true
		}
		if info, err := os.Stat(p); err == nil {
			files = append(files, info)
		}
	}
	rows, err := tx.db.Query("SELECT path FROM sessions")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return false, err
		}
		if names[path] {
			return true, nil
		}
		if info, err := os.Stat(path); err == nil {
			for _, f := range files {
				if os.SameFile(info, f) {
					return true, nil
				}
			}
		}
	}
	return false, rows.Err()
}

// 无法读取启动时间时保守回退到进程存在性，不把权限错误当作进程退出。
func processGone(pid int, start string) bool {
	if pid <= 0 {
		return false
	}
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return true
	}
	now := processStart(pid)
	return start != "" && now != "" && start != now
}

func (tx *session) CopyReferences(id string) (int, error) {
	if tx.db == nil {
		return 0, nil
	}
	rows, err := tx.db.Query("SELECT path,owner,waiter,owner_start,waiter_start,entry_id,next_entry,next_key FROM sessions WHERE entry_id=? OR next_entry=?", id, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var owner, waiter int
		var path, ownerStart, waiterStart, entry, nextEntry, nextKey string
		if err := rows.Scan(&path, &owner, &waiter, &ownerStart, &waiterStart, &entry, &nextEntry, &nextKey); err != nil {
			return 0, err
		}
		if processGone(owner, ownerStart) && processGone(waiter, waiterStart) {
			continue
		}
		if nextKey != "" {
			if key, err := pathKey(path, 0600); err == nil && key == nextKey {
				entry = nextEntry
			}
		}
		if entry == id {
			count++
		}
	}
	return count, rows.Err()
}

func copyPath(id string) string {
	return filepath.Join(os.TempDir(), "kubenav-"+id, "config")
}

// 文件归属由设备和 inode 标识，内容摘要只用于检测配置变更。
func copyKey(info os.FileInfo, mode os.FileMode) (string, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || info.Mode() != mode || int(st.Uid) != os.Geteuid() || (!info.IsDir() && st.Nlink != 1) {
		return "", errCopyIdentity
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino), nil
}

var errCopyIdentity = errors.New("invalid session copy identity")

func pathKey(path string, mode os.FileMode) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	return copyKey(info, mode)
}

func (tx *session) CreateCopy(scope, entry string, data []byte) (Lease, error) {
	if tx.db == nil || !model.ValidID(entry) || len(data) > maxConfigBytes {
		return Lease{}, errors.New("invalid session source")
	}
	if err := tx.reapCopies(); err != nil {
		return Lease{}, err
	}
	id, err := NewID()
	if err != nil {
		return Lease{}, err
	}
	l := Lease{ID: id, Scope: scope, EntryID: entry, Path: copyPath(id), Owner: os.Getpid()}
	dir := filepath.Dir(l.Path)
	if !filepath.IsAbs(dir) || strings.ContainsRune(dir, os.PathListSeparator) {
		return Lease{}, errors.New("invalid temporary directory for KUBECONFIG")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return Lease{}, err
	}
	err = writeCopy(l.Path, data, func(key string) error {
		dirKey, err := pathKey(dir, os.ModeDir|0700)
		if err != nil {
			return err
		}
		start := processStart(l.Owner)
		_, err = tx.db.Exec(`INSERT INTO sessions(id,scope,entry_id,path,digest,owner,waiter,dir_key,file_key,owner_start,waiter_start)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, scope, entry, l.Path, Digest(data), l.Owner, l.Owner, dirKey, key, start, start)
		return err
	})
	if err != nil {
		_ = tx.CloseCopy(l)
		_ = os.Remove(dir)
	}
	return l, err
}

// 先登记空文件身份，再写入敏感内容。写入期间中断也能辨认并回收。
func writeCopy(path string, data []byte, register func(string) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil {
		var key string
		key, err = copyKey(info, 0600)
		if err == nil {
			err = register(key)
		}
	}
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		if current, e := os.Lstat(path); e == nil && info != nil && os.SameFile(current, info) {
			_ = removeFile(path)
		}
	}
	return err
}

type copyRecord struct {
	Lease
	dirKey, fileKey, nextKey, digest, nextEntry, nextDigest, ownerStart string
}

func (tx *session) copyRecord(id, path string) (copyRecord, error) {
	var r copyRecord
	if tx.db == nil || !model.ValidID(id) || !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(filepath.Dir(path)) != "kubenav-"+id || filepath.Base(path) != "config" {
		return r, errCopyIdentity
	}
	r.ID, r.Path = id, path
	err := tx.db.QueryRow("SELECT scope,entry_id,digest,owner,next_entry,next_digest,dir_key,file_key,next_key,owner_start FROM sessions WHERE id=? AND path=?", id, path).Scan(&r.Scope, &r.EntryID, &r.digest, &r.Owner, &r.nextEntry, &r.nextDigest, &r.dirKey, &r.fileKey, &r.nextKey, &r.ownerStart)
	if err != nil {
		return r, err
	}
	if r.Owner <= 0 || !model.ValidID(r.EntryID) {
		return r, errCopyIdentity
	}
	return r, nil
}

func (tx *session) ReadCopy(id, path string) (Lease, []byte, error) {
	r, err := tx.copyRecord(id, path)
	if err != nil {
		return Lease{}, nil, err
	}
	if processGone(r.Owner, r.ownerStart) {
		return Lease{}, nil, errCopyIdentity
	}
	if key, err := pathKey(filepath.Dir(path), os.ModeDir|0700); err != nil || key != r.dirKey {
		return Lease{}, nil, errCopyIdentity
	}
	key, err := pathKey(path, 0600)
	if err != nil {
		return Lease{}, nil, err
	}
	if key != r.fileKey {
		if key != r.nextKey || !model.ValidID(r.nextEntry) {
			return Lease{}, nil, errCopyIdentity
		}
		r.EntryID, r.digest = r.nextEntry, r.nextDigest
	}
	data, err := readPrivateConfig(path)
	if err != nil {
		return Lease{}, nil, err
	}
	// 以实际文件身份确定改名是否生效。原地编辑不改变归属，由用例校验 YAML。
	if r.nextDigest != "" {
		if key == r.fileKey {
			if err := r.removePending(); err != nil {
				return Lease{}, nil, err
			}
		}
		if _, err := tx.db.Exec("UPDATE sessions SET entry_id=?,digest=?,file_key=?,next_entry='',next_digest='',next_key='' WHERE id=?", r.EntryID, r.digest, key, id); err != nil {
			return Lease{}, nil, err
		}
	}
	r.Edited = Digest(data) != r.digest
	return r.Lease, data, nil
}

func (r copyRecord) removePending() error {
	tmp := r.Path + ".next"
	key, err := pathKey(tmp, 0600)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || key != r.nextKey {
		return errCopyIdentity
	}
	return removeFile(tmp)
}

func (tx *session) ReplaceCopy(l Lease, data []byte) error {
	if _, _, err := tx.ReadCopy(l.ID, l.Path); err != nil {
		return err
	}
	if len(data) > maxConfigBytes || !model.ValidID(l.EntryID) {
		return errors.New("invalid session update")
	}
	tmp := l.Path + ".next"
	if err := writeCopy(tmp, data, func(key string) error {
		_, err := tx.db.Exec("UPDATE sessions SET next_entry=?,next_digest=?,next_key=? WHERE id=?", l.EntryID, Digest(data), key, l.ID)
		return err
	}); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.Path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(l.Path))
}

func (tx *session) CloseCopy(l Lease) error {
	current, err := tx.copyRecord(l.ID, l.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.Owner != l.Owner {
		return errors.New("session owner changed")
	}
	dir := filepath.Dir(l.Path)
	dirKey, err := pathKey(dir, os.ModeDir|0700)
	if !errors.Is(err, os.ErrNotExist) {
		if err != nil || dirKey != current.dirKey {
			return errCopyIdentity
		}
		pendingErr := current.removePending()
		key, err := pathKey(l.Path, 0600)
		if !errors.Is(err, os.ErrNotExist) {
			if err != nil || (key != current.fileKey && key != current.nextKey) {
				return errCopyIdentity
			}
			if err := removeFile(l.Path); err != nil {
				return err
			}
		}
		if pendingErr != nil && !errors.Is(pendingErr, errCopyIdentity) {
			return pendingErr
		}
		// 子程序留下的其他文件不属于 KubeNav，保留非空目录。
		if err := removeFile(dir); err != nil && !errors.Is(err, syscall.ENOTEMPTY) {
			return err
		}
	}
	_, err = tx.db.Exec("DELETE FROM sessions WHERE id=?", l.ID)
	return err
}

func (tx *session) reapCopies() error {
	rows, err := tx.db.Query("SELECT id,path,owner,waiter,owner_start,waiter_start FROM sessions")
	if err != nil {
		return err
	}
	defer rows.Close()
	var expired []Lease
	for rows.Next() {
		var l Lease
		var waiter int
		var ownerStart, waiterStart string
		if err := rows.Scan(&l.ID, &l.Path, &l.Owner, &waiter, &ownerStart, &waiterStart); err != nil {
			return err
		}
		if processGone(l.Owner, ownerStart) && processGone(waiter, waiterStart) && l.Path == copyPath(l.ID) {
			expired = append(expired, l)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, l := range expired {
		// 无法确认文件归属时保留现场，不递归删除目录。
		if err := tx.CloseCopy(l); err != nil && !errors.Is(err, errCopyIdentity) {
			return err
		}
	}
	return nil
}
