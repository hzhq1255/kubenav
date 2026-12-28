package storage

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func (tx *Session) Snapshot(path string, format SnapshotFormat) error {
	entries, err := tx.List()
	if err != nil {
		return err
	}
	return snapshotEntries(path, entries, format)
}

func snapshotEntries(path string, entries []model.Entry, format SnapshotFormat) error {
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

func ReadSnapshot(path string, format SnapshotFormat) ([]model.Entry, error) {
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
