package storage

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// LookupEntries 仅供 path 使用；不创建锁文件、不迁移、不恢复中断写入。
func (s Store) LookupEntries() ([]model.Entry, error) {
	lock, err := os.OpenFile(s.Root+".lock", syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := checkOpenPrivateFile(lock); err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	if err := privateDir(s.Root); err != nil {
		return nil, err
	}
	path := filepath.Join(s.Root, dbName)
	if err := privateFile(path); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path + "-journal"); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("library needs recovery")
	}
	db, err := openDB(path, "ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if err := validateSchema(db, version); err != nil {
		return nil, err
	}
	return listEntries(db, activeLayout(version))
}
