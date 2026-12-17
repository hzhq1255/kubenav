package library

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
)

// 从逻辑记录重建 v1，避免会话和已删除页面进入归档。
func writeV1Snapshot(path string, entries []catalog.Entry) error {
	db, err := openDB(path, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	if err := initSchema(db, archiveSchema); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range entries {
		if err := writeEntry(tx, Change{Entry: e}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (tx *Session) migrateV1() error {
	if tx.store.MigrationBackup == nil {
		return errors.New("v1 library requires a verified migration backup")
	}
	if _, err := databaseToken(tx.db); err != nil {
		return err
	}
	var integrity string
	if err := tx.db.QueryRow("PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("invalid library database integrity")
	}
	dir := filepath.Join(tx.store.Root, "backups")
	if err := makePrivateDir(dir); err != nil {
		return err
	}
	if err := syncDir(tx.store.Root); err != nil {
		return err
	}
	stage, err := tx.store.NewRestoreStage()
	if err != nil {
		return err
	}
	defer stage.Close()
	path := filepath.Join(dir, "pre-migration-v1-"+time.Now().Format("20060102-150405")+".tgz")
	if err := tx.store.MigrationBackup(tx, stage, path); err != nil {
		return fmt.Errorf("pre-migration backup %q: %w", path, err)
	}
	return upgradeV1(tx.db)
}

func upgradeV1(db *sql.DB) error {
	if err := validateSchema(db, archiveSchema); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(sessionsDDL); err != nil {
		return err
	}
	if _, err := tx.Exec("PRAGMA user_version = 2"); err != nil {
		return err
	}
	return tx.Commit()
}
