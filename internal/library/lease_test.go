package library

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestCopyRecoveryAndSnapshotBoundary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	store := storeFor(t, filepath.Join(dir, "library"))
	a, b := fixedChange("1", "one"), fixedChange("2", "two")
	mustApply(t, store, a, b)
	var l Lease
	if err := store.With(func(tx *Session) error {
		var err error
		l, err = tx.CreateCopy("run", a.Entry.ID, a.Data)
		if err != nil {
			return err
		}
		assertMode(t, l.Path, 0600)
		if err := createPrivateFile(l.Path+".next", b.Data); err != nil {
			return err
		}
		_, err = tx.db.Exec("UPDATE sessions SET next_entry=?,next_digest=?", b.Entry.ID, b.Entry.Digest)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.WithCopies(func(tx Copies) error {
		old, data, err := tx.ReadCopy(l.ID, l.Path)
		if err != nil || old.EntryID != a.Entry.ID || string(data) != "one" {
			t.Fatalf("before rename: %v", err)
		}
		old.EntryID = b.Entry.ID
		return tx.ReplaceCopy(old, b.Data)
	}); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot")
	if err := store.With(func(tx *Session) error {
		fresh, data, err := tx.ReadCopy(l.ID, l.Path)
		if err != nil || fresh.EntryID != b.Entry.ID || string(data) != "two" {
			t.Fatalf("after rename: %v", err)
		}
		if _, _, err := tx.ReadCopy(l.ID, store.Path(a.Entry.ID)); err == nil {
			t.Fatal("accepted substituted path")
		}
		return tx.Snapshot(snapshot)
	}); err != nil {
		t.Fatal(err)
	}
	if entries, err := ReadSnapshot(snapshot); err != nil || len(entries) != 2 {
		t.Fatalf("v1 snapshot: %v", err)
	}
	if err := store.WithCopies(func(tx Copies) error { return tx.CloseCopy(l) }); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, filepath.Dir(l.Path))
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
	store.MigrationBackup = func(_ SnapshotReader, _ RestoreStage, path string) error {
		if ok, _ := filepath.Match("pre-migration-v1-????????-??????.tgz", filepath.Base(path)); !ok {
			t.Fatal(path)
		}
		return failed
	}
	if err := store.With(func(*Session) error { t.Fatal("opened before migration"); return nil }); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if _, err := ReadSnapshot(path); err != nil {
		t.Fatal(err)
	}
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
	if err := upgradeV1(writer); err == nil {
		t.Fatal("migration committed through a read lock")
	}
	if err := hold.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSnapshot(path); err != nil {
		t.Fatalf("v1 schema not preserved: %v", err)
	}
	if err := upgradeV1(reader); err != nil {
		t.Fatal(err)
	}
	if err := checkSchema(reader); err != nil {
		t.Fatal(err)
	}
}
