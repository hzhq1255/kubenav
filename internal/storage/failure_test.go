package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func requireFailure(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("want failure containing %q, got %v", reason, err)
	}
}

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

func TestStorageRejectsAliasedRootsAndLocks(t *testing.T) {
	for _, root := range []string{"", "/"} {
		_, err := New(root)
		requireFailure(t, err, "")
	}
	dir := t.TempDir()
	s := storeFor(t, filepath.Join(dir, "library"))
	link := filepath.Join(dir, "loop")
	requireOK(t, os.Symlink(link, link))
	_, err := New(filepath.Join(link, "library"))
	requireFailure(t, err, "")
	_, err = s.LookupEntries()
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	lock := s.Root + ".lock"
	requireOK(t, os.Symlink(link, lock))
	requireFailure(t, s.CheckRestoreTarget(), "")
	requireOK(t, os.Remove(lock))
	requireOK(t, createPrivateFile(lock, nil))
	requireOK(t, os.Chmod(lock, 0644))
	requireFailure(t, s.CheckRestoreTarget(), "")
	_, err = s.LookupEntries()
	requireFailure(t, err, "")
	requireOK(t, os.Chmod(lock, 0600))
	requireOK(t, os.Symlink(dir, s.Root))
	requireFailure(t, s.CheckRestoreTarget(), "")
	_, err = s.LookupEntries()
	requireFailure(t, err, "")
	assertMissing(t, filepath.Join(dir, dbName))
}

func TestSnapshotAndSessionBoundaries(t *testing.T) {
	root := t.TempDir()
	s := storeFor(t, filepath.Join(root, "library"))
	a := fixedChange("1", "one")
	var closed *session
	path := filepath.Join(root, "snapshot")
	requireOK(t, s.withSession(func(tx *session) error {
		closed = tx
		for _, read := range []func(model.Entry) ([]byte, error){tx.Read, tx.ReadCurrent} {
			_, err := read(model.Entry{})
			requireFailure(t, err, "invalid entry")
			_, err = read(a.Entry)
			requireFailure(t, err, "does not exist")
		}
		_, err := tx.CopyReferences(a.Entry.ID)
		requireOK(t, err)
		requireOK(t, tx.Apply([]Change{a}))
		requireFailure(t, tx.Snapshot("", SnapshotLegacy), "empty")
		requireOK(t, tx.Snapshot(path, SnapshotLegacy))
		if err := tx.Snapshot(path, SnapshotLegacy); !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
		return nil
	}))
	for _, read := range []func(model.Entry) ([]byte, error){closed.Read, closed.ReadCurrent} {
		_, err := read(a.Entry)
		requireFailure(t, err, "closed")
	}
	requireFailure(t, closed.Apply([]Change{a}), "closed")
	_, err := closed.SnapshotInventory()
	requireFailure(t, err, "closed")
	requireFailure(t, closed.Snapshot(path, SnapshotLegacy), "closed")
	_, err = ReadSnapshot(root, SnapshotLegacy)
	requireFailure(t, err, "regular")
	entries, err := ReadSnapshot(path, SnapshotLegacy)
	requireOK(t, err)
	if len(entries) != 1 || entries[0].ID != a.Entry.ID {
		t.Fatal("snapshot changed")
	}
	// 恢复和普通打开都必须拒绝缺表、非法元数据和失效的事务标识。
	for _, stmt := range []string{"UPDATE entries SET tags='null'", "UPDATE entries SET digest='bad'", "DELETE FROM storage_state", "DROP TABLE entries"} {
		t.Run(stmt, func(t *testing.T) {
			broken := storeFor(t, filepath.Join(t.TempDir(), "broken"))
			mustApply(t, broken, a)
			requireOK(t, broken.withSession(func(tx *session) error { _, err := tx.db.Exec(stmt); return err }))
			requireFailure(t, broken.withSession(func(tx *session) error { _, err := tx.List(); return err }), "")
			assertMode(t, broken.Path(a.Entry.ID), 0600)
		})
	}
}

func TestRecoveryBlocksFurtherWritesOnConflict(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := fixedChange("1", "before")
	b := replacement(a, "after")
	mustApply(t, s, a)
	requireOK(t, s.withSession(func(tx *session) error {
		// 未发布清单的准备阶段可丢弃，已发布但损坏的清单必须保留。
		dir := tx.transactionPath()
		requireOK(t, makePrivateDir(dir))
		requireOK(t, createPrivateFile(filepath.Join(dir, "partial"), nil))
		requireOK(t, tx.Apply([]Change{b}))
		assertSession(t, tx, b)
		requireOK(t, makePrivateDir(dir))
		log := filepath.Join(dir, manifestName)
		requireOK(t, createPrivateFile(log, []byte("{")))
		requireFailure(t, tx.Apply([]Change{a}), "manifest")
		requireFailure(t, tx.Apply([]Change{a}), "manifest")
		assertMode(t, log, 0600)
		requireOK(t, os.Remove(log))
		return nil
	}))
	requireOK(t, s.withSession(func(tx *session) error { assertSession(t, tx, b); return nil }))
}

func TestCredentialCorruptionBlocksWrites(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := fixedChange("1", "before")
	b := replacement(a, "after")
	mustApply(t, s, a)
	path := s.Path(a.Entry.ID)
	requireOK(t, s.withSession(func(tx *session) error {
		requireOK(t, os.Truncate(path, maxConfigBytes+1))
		requireFailure(t, tx.Apply([]Change{b}), "exceeds")
		requireOK(t, os.Remove(path))
		if err := tx.Apply([]Change{{Entry: b.Entry, Adopt: true}}); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		requireOK(t, createPrivateFile(path, a.Data))
		assertSession(t, tx, a)
		_, err := tx.db.Exec("UPDATE entries SET digest='bad'")
		requireOK(t, err)
		requireFailure(t, tx.Apply([]Change{b}), "invalid existing entry digest")
		data, err := tx.Read(a.Entry)
		requireOK(t, err)
		if string(data) != "before" {
			t.Fatal("changed file with corrupt catalog")
		}
		return nil
	}))
}

func TestInterruptedCopyDoesNotDeleteForeignPendingFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	s := storeFor(t, filepath.Join(root, "library"))
	a := fixedChange("1", "one")
	mustApply(t, s, a)
	requireOK(t, s.withSession(func(tx *session) error {
		l, err := tx.CreateCopy("run", a.Entry.ID, a.Data)
		requireOK(t, err)
		tmp := l.Path + ".next"
		requireOK(t, createPrivateFile(tmp, []byte("other writer")))
		// 改名前中断，暂存文件已被其他文件替换。
		_, err = tx.db.Exec("UPDATE sessions SET next_entry=?, next_digest=?, next_key='replaced' WHERE id=?", a.Entry.ID, a.Entry.Digest, l.ID)
		requireOK(t, err)
		_, _, err = tx.ReadCopy(l.ID, l.Path)
		if !errors.Is(err, errCopyIdentity) {
			t.Fatalf("accepted foreign pending file: %v", err)
		}
		requireOK(t, os.Remove(l.Path))
		_, _, err = tx.ReadCopy(l.ID, l.Path)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		requireOK(t, tx.CloseCopy(l))
		data, err := os.ReadFile(tmp)
		requireOK(t, err)
		if string(data) != "other writer" {
			t.Fatal("modified foreign pending file")
		}
		return nil
	}))
}

func TestInterruptedInstallPreservesEvidence(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := fixedChange("1", "before")
	b := replacement(a, "after")
	mustApply(t, s, a)
	var token string
	requireOK(t, s.withSession(func(tx *session) error {
		var err error
		token, err = databaseToken(tx.db)
		return err
	}))
	dir := filepath.Join(s.Root, transactionDir)
	path := s.Path(a.Entry.ID)
	log := filepath.Join(dir, manifestName)
	requireOK(t, makePrivateDir(dir))
	file := fileChange{ID: a.Entry.ID, Old: a.Entry.Digest, New: b.Entry.Digest}
	m := manifest{PreviousToken: &token, Token: strings.Repeat("2", 32), Files: []fileChange{file}}
	write := func(v any) {
		data, err := json.Marshal(v)
		requireOK(t, err)
		requireOK(t, os.WriteFile(log, data, 0600))
	}
	reject := func(reason, contents string) {
		t.Helper()
		requireFailure(t, s.withSession(func(*session) error { t.Fatal("opened unresolved transaction"); return nil }), reason)
		assertMode(t, log, 0600)
		data, err := os.ReadFile(path)
		requireOK(t, err)
		if string(data) != contents {
			t.Fatal("overwrote unverified state")
		}
	}
	write(map[string]string{"unknown": "field"})
	reject("invalid library transaction manifest", "before")
	write(manifest{Token: token})
	reject("invalid library transaction manifest", "before")
	write(manifest{PreviousToken: &token, Token: m.Token, Files: []fileChange{file, file}})
	reject("invalid library transaction file", "before")
	other := strings.Repeat("3", 32)
	write(manifest{PreviousToken: &other, Token: m.Token, Files: m.Files})
	reject("does not match", "before")
	write(m)
	requireOK(t, os.WriteFile(path, []byte("external"), 0600))
	reject("differs from both", "external")
	requireOK(t, os.WriteFile(path, b.Data, 0600))
	old := filepath.Join(dir, a.Entry.ID+".old")
	requireOK(t, createPrivateFile(old, b.Data))
	reject("cannot install staged", "after")
	requireOK(t, os.WriteFile(old, a.Data, 0600))
	requireOK(t, s.withSession(func(tx *session) error { assertSession(t, tx, a); return nil }))
	assertMissing(t, dir)
}

func TestRejectedBatchLeavesNoPartialWrite(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a, b := fixedChange("1", "one"), fixedChange("2", "two")
	changed := replacement(a, "edited")
	invalid := a
	invalid.Entry.Name = ""
	requireOK(t, s.withSession(func(tx *session) error {
		requireOK(t, tx.Apply(nil))
		for _, batch := range [][]Change{{a, a}, {{Entry: a.Entry, Delete: true, Data: a.Data}}, {invalid}, {{Entry: a.Entry, Data: b.Data}}, {{Entry: a.Entry, Delete: true}}} {
			requireFailure(t, tx.Apply(batch), "")
			assertMissing(t, filepath.Join(s.Root, dbName))
		}
		return tx.Apply([]Change{a})
	}))
	requireOK(t, createPrivateFile(s.Path(b.Entry.ID), []byte("untracked")))
	requireOK(t, s.withSession(func(tx *session) error {
		requireFailure(t, tx.Apply([]Change{{Entry: changed.Entry}}), "metadata-only")
		requireFailure(t, tx.Apply([]Change{changed, {Entry: b.Entry, Delete: true}}), "does not exist")
		requireFailure(t, tx.Apply([]Change{changed, b}), "untracked")
		assertSession(t, tx, a)
		assertMissing(t, tx.transactionPath())
		data, err := os.ReadFile(s.Path(b.Entry.ID))
		requireOK(t, err)
		if string(data) != "untracked" {
			t.Fatal("overwrote untracked entry")
		}
		return nil
	}))
}

func TestCopyOwnerAndPendingIdentity(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	s := storeFor(t, filepath.Join(root, "library"))
	a, b := fixedChange("1", "one"), fixedChange("2", "two")
	mustApply(t, s, a, b)
	requireOK(t, s.withSession(func(tx *session) error {
		l, err := tx.CreateCopy("run", a.Entry.ID, a.Data)
		requireOK(t, err)
		stale := l
		stale.Owner++
		requireFailure(t, tx.SetCopyOwner(stale, os.Getpid()), "owner changed")
		requireFailure(t, tx.CloseCopy(stale), "owner changed")
		stale = l
		stale.EntryID = "invalid"
		requireFailure(t, tx.ReplaceCopy(stale, b.Data), "invalid session update")
		dir := filepath.Dir(l.Path)
		requireOK(t, os.Chmod(dir, 0755))
		requireFailure(t, tx.ReplaceCopy(l, b.Data), "identity")
		requireFailure(t, tx.CloseCopy(l), "identity")
		requireOK(t, os.Chmod(dir, 0700))
		l.EntryID = b.Entry.ID
		requireOK(t, tx.ReplaceCopy(l, b.Data))
		for id, want := range map[string]int{a.Entry.ID: 0, b.Entry.ID: 1} {
			n, err := tx.CopyReferences(id)
			requireOK(t, err)
			if n != want {
				t.Fatalf("wrong references after rename: %d", n)
			}
		}
		// 在更新来源记录之前，未知文件占用了暂存路径。
		requireOK(t, createPrivateFile(l.Path+".next", a.Data))
		current, data, err := tx.ReadCopy(l.ID, l.Path)
		requireOK(t, err)
		if current.EntryID != b.Entry.ID || string(data) != "two" {
			t.Fatal("lost committed rename")
		}
		if err := tx.ReplaceCopy(l, a.Data); !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
		requireOK(t, tx.CloseCopy(l))
		assertMissing(t, l.Path)
		assertMode(t, l.Path+".next", 0600)
		return nil
	}))
}

func TestRestoreAndLookupRejectUnsafeLayout(t *testing.T) {
	for _, name := range []string{"missing database", "pending transaction", "journal", "database mode", "config mode", "backup link", "orphan backup", "untracked config", "foreign schema", "corrupt database"} {
		t.Run(name, func(t *testing.T) {
			s := storeFor(t, filepath.Join(t.TempDir(), "library"))
			db := filepath.Join(s.Root, dbName)
			configs := filepath.Join(s.Root, configDir)
			backups := filepath.Join(s.Root, "backups")
			a := fixedChange("1", "one")
			mustApply(t, s, a)
			mustApply(t, s, Change{Entry: a.Entry, Delete: true})
			switch name {
			case "missing database", "pending transaction", "orphan backup":
				requireOK(t, os.Remove(db))
				switch name {
				case "missing database":
					requireOK(t, createPrivateFile(s.Path(a.Entry.ID), a.Data))
				case "pending transaction":
					requireOK(t, makePrivateDir(filepath.Join(s.Root, transactionDir)))
				case "orphan backup":
					requireOK(t, makePrivateDir(backups))
				}
			case "journal":
				requireOK(t, createPrivateFile(db+"-journal", nil))
			case "database mode":
				requireOK(t, os.Chmod(db, 0644))
			case "config mode":
				requireOK(t, os.Chmod(configs, 0755))
			case "backup link":
				requireOK(t, os.Symlink(configs, backups))
			case "untracked config":
				requireOK(t, createPrivateFile(s.Path(a.Entry.ID), a.Data))
			case "foreign schema":
				requireOK(t, s.withSession(func(tx *session) error { _, err := tx.db.Exec("PRAGMA user_version = 99"); return err }))
			case "corrupt database":
				requireOK(t, os.WriteFile(db, []byte("not SQLite"), 0600))
			}
			requireFailure(t, s.CheckRestoreTarget(), "")
			switch name {
			case "config mode", "backup link", "untracked config":
				// path 只读目录记录，不要求凭据文件可用。
				_, err := s.LookupEntries()
				requireOK(t, err)
			default:
				_, err := s.LookupEntries()
				requireFailure(t, err, "")
			}
			if name == "journal" {
				assertMode(t, db+"-journal", 0600)
			}
		})
	}
}

func TestRestoreRejectsUnsealedAndInconsistentStage(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := fixedChange("1", "one")
	stage, err := s.NewRestoreStage()
	requireOK(t, err)
	defer stage.Close()
	entries := []model.Entry{a.Entry}
	requireFailure(t, stage.Install(), "not sealed")
	requireFailure(t, stage.Seal(entries), "")
	requireOK(t, createPrivateFile(stage.SnapshotPath(), nil))
	requireOK(t, writeV1Snapshot(stage.SnapshotPath(), entries))
	_, err = stage.ReadEntries(SnapshotLegacy)
	requireOK(t, err)
	requireFailure(t, stage.Seal(entries), "do not match")
	other := stage.ConfigPath(strings.Repeat("2", 32))
	requireOK(t, createPrivateFile(other, a.Data))
	requireFailure(t, stage.Seal(entries), "do not match")
	path := stage.ConfigPath(a.Entry.ID)
	requireOK(t, os.Rename(other, path))
	requireOK(t, os.Chmod(path, 0644))
	requireFailure(t, stage.Seal(entries), "0600")
	requireFailure(t, stage.Install(), "not sealed")
	assertMissing(t, s.Root)
	requireOK(t, os.Chmod(path, 0600))
	requireOK(t, stage.Seal(entries))
	requireOK(t, stage.Install())
	requireOK(t, s.withSession(func(tx *session) error { assertSession(t, tx, a); return nil }))
}

func TestCopyRegistrationAndAbandonedOwner(t *testing.T) {
	root := t.TempDir()
	s := storeFor(t, filepath.Join(root, "library"))
	a := fixedChange("1", "one")
	mustApply(t, s, a)
	requireOK(t, s.withSession(func(tx *session) error {
		for _, dir := range []string{root + ":other", filepath.Join(root, "missing")} {
			t.Setenv("TMPDIR", dir)
			_, err := tx.CreateCopy("session", a.Entry.ID, a.Data)
			requireFailure(t, err, "")
		}
		t.Setenv("TMPDIR", root)
		_, err := tx.CreateCopy("run", "invalid", a.Data)
		requireFailure(t, err, "invalid session source")
		_, err = tx.CreateCopy("unknown", a.Entry.ID, a.Data)
		requireFailure(t, err, "")
		if matches, err := filepath.Glob(filepath.Join(root, "kubenav-*")); err != nil || len(matches) != 0 {
			t.Fatal("failed registration leaked files")
		}
		l, err := tx.CreateCopy("session", a.Entry.ID, a.Data)
		requireOK(t, err)
		// 不存在的 PID；等待进程仍在时不得回收。
		const gone = 2147483647
		requireOK(t, tx.SetCopyOwner(l, gone))
		_, _, err = tx.ReadCopy(l.ID, l.Path)
		requireFailure(t, err, "identity")
		requireOK(t, tx.reapCopies())
		assertMode(t, l.Path, 0600)
		_, err = tx.db.Exec("UPDATE sessions SET waiter=? WHERE id=?", gone, l.ID)
		requireOK(t, err)
		requireOK(t, tx.reapCopies())
		assertMissing(t, filepath.Dir(l.Path))
		return nil
	}))
}
