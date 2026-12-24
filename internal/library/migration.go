package library

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
)

// 从逻辑记录重建快照，避免会话和已删除页面进入归档。
func writeSnapshot(path string, entries []catalog.Entry, layout dbLayout) error {
	db, err := openDB(path, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	if err := initSchema(db, layout); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range entries {
		if err := writeEntry(tx, Change{Entry: e}, layout); err != nil {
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

func (s migrationSnapshot) Snapshot(path string, format SnapshotFormat) error {
	if format != SnapshotLegacy {
		return errors.New("migration requires a legacy snapshot")
	}
	return snapshotEntries(path, s.entries, format)
}

func (s migrationSnapshot) Read(e catalog.Entry) ([]byte, error) { return s.tx.Read(e) }

func (tx *Session) checkLegacyIntegrity() error {
	if _, err := databaseToken(tx.db); err != nil {
		return err
	}
	var integrity string
	if err := tx.db.QueryRow("PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("invalid library database integrity")
	}
	return nil
}

func (tx *Session) migrate() error {
	if tx.store.MigrationBackup == nil {
		return fmt.Errorf("v%d library requires a verified migration backup", tx.version)
	}
	if err := tx.checkLegacyIntegrity(); err != nil {
		return err
	}
	if tx.version == 2 {
		if err := tx.checkMigrationSessions(); err != nil {
			return err
		}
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
	path, err := migrationBackupPath(dir, tx.version, time.Now())
	if err != nil {
		return err
	}
	if err := tx.store.MigrationBackup(migrationSnapshot{tx, entries}, stage, path); err != nil {
		return fmt.Errorf("pre-migration backup %q: %w", path, err)
	}
	for _, e := range entries {
		if _, err := tx.Read(e); err != nil {
			return err
		}
	}
	// 逐项复核摘要无法发现备份期间新增的未登记文件。
	if _, err := tx.store.configInventory(entries); err != nil {
		return err
	}
	return upgrade(tx.db, activeLayout(tx.version), changed...)
}

// 回读或复核失败后保留已发布的归档。同秒重试另选空闲名称，发布仍由归档层独占完成。
func migrationBackupPath(dir string, version int, now time.Time) (string, error) {
	base := filepath.Join(dir, fmt.Sprintf("pre-migration-v%d-%s", version, now.Format("20060102-150405")))
	path := base + ".tgz"
	for n := 1; ; n++ {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path, nil
		} else if err != nil {
			return "", err
		}
		path = fmt.Sprintf("%s-%d.tgz", base, n)
	}
}

// 只判断旧进程是否仍在使用副本。过期记录保留给正常回收流程，升级失败不改动会话。
func (tx *Session) checkMigrationSessions() error {
	rows, err := tx.db.Query("SELECT owner,waiter,owner_start,waiter_start FROM sessions")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var owner, waiter int
		var ownerStart, waiterStart string
		if err := rows.Scan(&owner, &waiter, &ownerStart, &waiterStart); err != nil {
			return err
		}
		if !processGone(owner, ownerStart) || !processGone(waiter, waiterStart) {
			return errors.New("close active sessions before upgrading the library")
		}
	}
	return rows.Err()
}

func upgrade(db *sql.DB, from dbLayout, changed ...catalog.Entry) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := validateLayout(tx, from); err != nil {
		return err
	}
	for _, e := range changed {
		if _, err := tx.Exec("UPDATE entries SET digest=? WHERE id=?", e.Digest, e.ID); err != nil {
			return err
		}
	}
	if !from.sessions {
		if _, err := tx.Exec(sessionsDDL); err != nil {
			return err
		}
	}
	if from.version == 1 {
		if _, err := tx.Exec("PRAGMA user_version = 2"); err != nil {
			return err
		}
		if err := validateSchema(tx, 2); err != nil {
			return err
		}
	}
	if !from.probe {
		// 使用新建库的原始 DDL，避免 SQLite 重写建表文本后与严格校验不一致。
		for _, stmt := range []string{
			"ALTER TABLE entries RENAME TO old_entries",
			entriesDDL,
			"INSERT INTO entries (" + entryColumns + ") SELECT " + entryColumns + " FROM old_entries",
			"DROP TABLE old_entries",
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("PRAGMA user_version = 3"); err != nil {
		return err
	}
	if err := checkSchema(tx); err != nil {
		return err
	}
	return tx.Commit()
}
