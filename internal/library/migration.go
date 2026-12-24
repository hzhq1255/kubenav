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

// 升级前只在内存中更新摘要。归档写入时逐条复核摘要、YAML 和原 context，
// 回读验证成功后才将新摘要和 Schema 在同一事务提交。
type migrationSnapshot struct {
	tx      *Session
	entries []catalog.Entry
}

func (s migrationSnapshot) SnapshotInventory() ([]SnapshotEntry, error) {
	return s.tx.store.configInventory(s.entries)
}
func (s migrationSnapshot) Snapshot(path string) error           { return snapshotEntries(path, s.entries) }
func (s migrationSnapshot) Read(e catalog.Entry) ([]byte, error) { return s.tx.Read(e) }

func (tx *Session) checkV1Integrity() error {
	if _, err := databaseToken(tx.db); err != nil {
		return err
	}
	var integrity string
	if err := tx.db.QueryRow("PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("invalid library database integrity")
	}
	return nil
}

func (tx *Session) migrateV1() error {
	if tx.store.MigrationBackup == nil {
		return errors.New("v1 library requires a verified migration backup")
	}
	if err := tx.checkV1Integrity(); err != nil {
		return err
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
	entries, err := tx.List()
	if err != nil {
		return err
	}
	var changed []catalog.Entry
	for i, e := range entries {
		data, err := tx.ReadCurrent(e)
		if err != nil {
			return err
		}
		if digest := Digest(data); digest != e.Digest {
			entries[i].Digest = digest
			changed = append(changed, entries[i])
		}
	}
	if err := tx.store.MigrationBackup(migrationSnapshot{tx, entries}, stage, path); err != nil {
		return fmt.Errorf("pre-migration backup %q: %w", path, err)
	}
	for _, e := range entries {
		if _, err := tx.Read(e); err != nil {
			return err
		}
	}
	return upgradeV1(tx.db, changed...)
}

func upgradeV1(db *sql.DB, changed ...catalog.Entry) error {
	if err := validateSchema(db, archiveSchema); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range changed {
		if _, err := tx.Exec("UPDATE entries SET digest=? WHERE id=?", e.Digest, e.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(sessionsDDL); err != nil {
		return err
	}
	if _, err := tx.Exec("PRAGMA user_version = 2"); err != nil {
		return err
	}
	return tx.Commit()
}
