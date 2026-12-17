package library

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/catalog"
)

// Lease 是一次 shell 或 run 在当前库中持有的副本。
type Lease struct {
	ID, Scope, EntryID, Path string
	Owner                    int
}

type Copies interface {
	Transaction
	CreateCopy(scope, entry string, data []byte) (Lease, error)
	ReadCopy(id, path string) (Lease, []byte, error)
	ReplaceCopy(Lease, []byte) error
	CloseCopy(Lease) error
	SetCopyOwner(Lease, int) error
}

func (s Store) WithCopies(fn func(Copies) error) error {
	return s.With(func(tx *Session) error { return fn(tx) })
}

func (tx *Session) SetCopyOwner(l Lease, pid int) error {
	if _, _, err := tx.ReadCopy(l.ID, l.Path); err != nil {
		return err
	}
	_, err := tx.db.Exec("UPDATE sessions SET owner=? WHERE id=?", pid, l.ID)
	return err
}

func (tx *Session) CopyReferences(id string) (int, error) {
	if tx.db == nil {
		return 0, nil
	}
	rows, err := tx.db.Query("SELECT id,path FROM sessions WHERE entry_id=? OR next_entry=?", id, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var leases []Lease
	for rows.Next() {
		var l Lease
		if err := rows.Scan(&l.ID, &l.Path); err != nil {
			return 0, err
		}
		leases = append(leases, l)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	count := 0
	for _, l := range leases {
		active, _, err := tx.ReadCopy(l.ID, l.Path)
		if err != nil {
			return 0, err
		}
		if active.EntryID == id {
			count++
		}
	}
	return count, nil
}

func copyPath(id string) string {
	return filepath.Join(os.TempDir(), "kubenav-"+id, "config")
}

func (tx *Session) CreateCopy(scope, entry string, data []byte) (Lease, error) {
	if tx.db == nil || !catalog.ValidID(entry) || len(data) > maxConfigBytes {
		return Lease{}, errors.New("invalid session source")
	}
	if err := tx.reapCopies(); err != nil {
		return Lease{}, err
	}
	id, err := NewID()
	if err != nil {
		return Lease{}, err
	}
	l := Lease{id, scope, entry, copyPath(id), os.Getpid()}
	dir := filepath.Dir(l.Path)
	if !filepath.IsAbs(dir) || strings.ContainsRune(dir, os.PathListSeparator) {
		return Lease{}, errors.New("invalid temporary directory for KUBECONFIG")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return Lease{}, err
	}
	if err := createPrivateFile(l.Path, data); err != nil {
		_ = os.Remove(dir)
		return Lease{}, err
	}
	_, err = tx.db.Exec("INSERT INTO sessions(id,scope,entry_id,path,digest,owner,waiter) VALUES(?,?,?,?,?,?,?)", id, scope, entry, l.Path, Digest(data), l.Owner, l.Owner)
	if err != nil {
		_ = os.Remove(l.Path)
		_ = os.Remove(dir)
	}
	return l, err
}

func (tx *Session) ReadCopy(id, path string) (Lease, []byte, error) {
	var l Lease
	var digest, nextEntry, nextDigest string
	invalid := errors.New("invalid session copy")
	if tx.db == nil || !catalog.ValidID(id) || !filepath.IsAbs(path) || filepath.Base(filepath.Dir(path)) != "kubenav-"+id || filepath.Base(path) != "config" {
		return l, nil, invalid
	}
	l.ID, l.Path = id, path
	err := tx.db.QueryRow("SELECT scope,entry_id,digest,owner,next_entry,next_digest FROM sessions WHERE id=? AND path=?", id, path).Scan(&l.Scope, &l.EntryID, &digest, &l.Owner, &nextEntry, &nextDigest)
	if err != nil || l.Owner <= 0 || privateDir(filepath.Dir(path)) != nil {
		return Lease{}, nil, invalid
	}
	data, err := readPrivateConfig(path)
	if err != nil {
		return Lease{}, nil, err
	}
	// 先写意向、再改名。改名前中断时暂存文件仍在；改名后以新摘要为准。
	if nextDigest != "" {
		if _, err := os.Lstat(path + ".next"); errors.Is(err, os.ErrNotExist) {
			l.EntryID, digest = nextEntry, nextDigest
		} else if err != nil {
			return Lease{}, nil, err
		}
	}
	if Digest(data) != digest || !catalog.ValidID(l.EntryID) {
		return Lease{}, nil, invalid
	}
	if nextDigest != "" {
		if _, err := tx.db.Exec("UPDATE sessions SET entry_id=?,digest=?,next_entry='',next_digest='' WHERE id=?", l.EntryID, digest, id); err != nil {
			return Lease{}, nil, err
		}
	}
	return l, data, nil
}

func (tx *Session) ReplaceCopy(l Lease, data []byte) error {
	if _, _, err := tx.ReadCopy(l.ID, l.Path); err != nil {
		return err
	}
	if len(data) > maxConfigBytes || !catalog.ValidID(l.EntryID) {
		return errors.New("invalid session update")
	}
	tmp := l.Path + ".next"
	if err := removeFile(tmp); err != nil {
		return err
	}
	if err := createPrivateFile(tmp, data); err != nil {
		return err
	}
	if _, err := tx.db.Exec("UPDATE sessions SET next_entry=?,next_digest=? WHERE id=?", l.EntryID, Digest(data), l.ID); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.Path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(l.Path))
}

func (tx *Session) CloseCopy(l Lease) error {
	current, _, err := tx.ReadCopy(l.ID, l.Path)
	if err != nil {
		return err
	}
	if current.Owner != l.Owner {
		return errors.New("session owner changed")
	}
	if err := removeFile(l.Path + ".next"); err != nil {
		return err
	}
	if err := os.Remove(l.Path); err != nil {
		return err
	}
	if err := os.Remove(filepath.Dir(l.Path)); err != nil {
		return err
	}
	_, err = tx.db.Exec("DELETE FROM sessions WHERE id=?", l.ID)
	return err
}

func (tx *Session) reapCopies() error {
	rows, err := tx.db.Query("SELECT id,path,owner,waiter FROM sessions")
	if err != nil {
		return err
	}
	defer rows.Close()
	var expired []Lease
	for rows.Next() {
		var l Lease
		var waiter int
		if err := rows.Scan(&l.ID, &l.Path, &l.Owner, &waiter); err != nil {
			return err
		}
		if l.Owner > 0 && waiter > 0 && l.Path == copyPath(l.ID) && errors.Is(syscall.Kill(l.Owner, 0), syscall.ESRCH) && errors.Is(syscall.Kill(waiter, 0), syscall.ESRCH) {
			expired = append(expired, l)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, l := range expired {
		// 无法确认文件归属时保留现场，不递归删除目录。
		if _, _, err := tx.ReadCopy(l.ID, l.Path); err == nil {
			if err := tx.CloseCopy(l); err != nil {
				return err
			}
		}
	}
	return nil
}
