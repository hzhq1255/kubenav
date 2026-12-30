package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestMigrationRechecksFilesAndRetries(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := fixedChange("1", "original")
	b := replacement(a, "edited")
	db := filepath.Join(s.Root, dbName)
	path := s.Path(a.Entry.ID)
	requireOK(t, makePrivateDir(s.Root))
	requireOK(t, makePrivateDir(filepath.Dir(path)))
	requireOK(t, createPrivateFile(db, nil))
	requireOK(t, writeV1Snapshot(db, []model.Entry{a.Entry}))
	blocked := func(*session) error { t.Fatal("opened incomplete migration"); return nil }
	requireFailure(t, s.withSession(blocked), "verified migration backup")
	// 模拟备份完成后、提交前，另一程序又改写了源文件。
	changeAgain := true
	s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
		items, err := src.SnapshotInventory()
		requireOK(t, err)
		if len(items) != 1 || items[0].Digest != b.Entry.Digest {
			t.Fatal("stale inventory")
		}
		requireOK(t, src.Snapshot(stage.SnapshotPath(), SnapshotLegacy))
		entries, err := stage.ReadEntries(SnapshotLegacy)
		requireOK(t, err)
		if len(entries) != 1 || entries[0].Digest != b.Entry.Digest {
			t.Fatal("stale archive")
		}
		data, err := src.Read(entries[0])
		requireOK(t, err)
		if string(data) != "edited" {
			t.Fatal("unexpected backup data")
		}
		if changeAgain {
			return os.WriteFile(path, []byte("concurrent"), 0600)
		}
		return nil
	}
	backups := filepath.Join(s.Root, "backups")
	requireOK(t, createPrivateFile(backups, nil))
	requireFailure(t, s.withSession(blocked), "")
	requireOK(t, os.Remove(backups))
	if err := s.withSession(blocked); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	requireOK(t, createPrivateFile(path, b.Data))
	requireFailure(t, s.withSession(blocked), "digest mismatch")
	old, err := ReadSnapshot(db, SnapshotLegacy)
	requireOK(t, err)
	if len(old) != 1 || old[0].Digest != a.Entry.Digest {
		t.Fatal("failed migration changed v1")
	}
	changeAgain = false
	requireOK(t, os.WriteFile(path, b.Data, 0600))
	requireOK(t, s.withSession(func(tx *session) error { assertSession(t, tx, b); return checkSchema(tx.db) }))
}

func TestFailedMigrationLeavesV1Readable(t *testing.T) {
	store := storeFor(t, filepath.Join(t.TempDir(), "library"))
	if err := makePrivateDir(store.Root); err != nil {
		t.Fatal(err)
	}
	if err := makePrivateDir(filepath.Join(store.Root, configDir)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root, dbName)
	if err := createPrivateFile(path, nil); err != nil {
		t.Fatal(err)
	}
	if err := writeV1Snapshot(path, nil); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("backup verification failed")
	var target string
	store.MigrationBackup = func(_ SnapshotReader, _ RestoreStage, path string) error {
		target = path
		if ok, _ := filepath.Match("pre-migration-v1-????????-??????.tgz", filepath.Base(path)); !ok {
			t.Fatal(path)
		}
		return failed
	}
	var failure *MigrationBackupError
	if err := store.withSession(func(*session) error { t.Fatal("opened before migration"); return nil }); !errors.Is(err, failed) ||
		!errors.As(err, &failure) || failure.Path() != target || target == "" {
		t.Fatalf("迁移错误未保留备份路径或原始原因：%v", err)
	}
	if _, err := ReadSnapshot(path, SnapshotLegacy); err != nil {
		t.Fatal(err)
	}
	blockUpgradeCommit(t, path, 1)
	if _, err := ReadSnapshot(path, SnapshotLegacy); err != nil {
		t.Fatalf("v1 schema not preserved: %v", err)
	}
	reader, err := openDB(path, "rw")
	requireOK(t, err)
	defer reader.Close()
	requireOK(t, upgrade(reader, activeLayout(1)))
	requireOK(t, checkSchema(reader))
}

func blockUpgradeCommit(t *testing.T, path string, version int, changed ...model.Entry) {
	t.Helper()
	// 独立连接持有共享读锁，允许迁移事务执行 DDL，但阻止提交。
	writer, err := openDB(path, "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec("PRAGMA busy_timeout=0"); err != nil {
		t.Fatal(err)
	}
	reader, err := openDB(path, "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	hold, err := reader.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	var count int
	if err := hold.QueryRow("SELECT count(*) FROM entries").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := upgrade(writer, activeLayout(version), changed...); err == nil {
		t.Fatal("migration committed through a read lock")
	}
	if err := hold.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}
