package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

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

func TestCopyCleanupOwnershipAndRetry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	s := storeFor(t, filepath.Join(dir, "library"))
	a := fixedChange("1", "one")
	mustApply(t, s, a)
	if err := s.withSession(func(tx *session) error {
		create := func() Lease {
			l, err := tx.CreateCopy("run", a.Entry.ID, a.Data)
			if err != nil {
				t.Fatal(err)
			}
			return l
		}
		l := create()
		if err := os.Remove(l.Path); err != nil {
			return err
		}
		if err := tx.CloseCopy(l); err != nil {
			return err
		}
		if err := tx.CloseCopy(l); err != nil {
			return err
		}
		assertMissing(t, filepath.Dir(l.Path))
		l = create()
		other := filepath.Join(dir, "other")
		if err := createPrivateFile(other, a.Data); err != nil {
			return err
		}
		if err := os.Rename(other, l.Path); err != nil {
			return err
		}
		if _, _, err := tx.ReadCopy(l.ID, l.Path); !errors.Is(err, errCopyIdentity) {
			t.Fatal("accepted replacement")
		}
		if err := tx.CloseCopy(l); !errors.Is(err, errCopyIdentity) {
			t.Fatal("removed replacement")
		}
		if _, err := tx.db.Exec("UPDATE sessions SET owner_start='reused',waiter_start='reused'"); err != nil {
			return err
		}
		if processStart(os.Getpid()) != "" {
			if n, err := tx.CopyReferences(a.Entry.ID); err != nil || n != 0 {
				t.Fatalf("stale reference: %d %v", n, err)
			}
		}
		if err := tx.reapCopies(); err != nil {
			return err
		}
		assertMode(t, l.Path, 0600)
		if err := os.Remove(l.Path); err != nil {
			return err
		}
		if err := os.Symlink(s.Path(a.Entry.ID), l.Path); err != nil {
			return err
		}
		if err := tx.CloseCopy(l); !errors.Is(err, errCopyIdentity) {
			t.Fatal("accepted symlink")
		}
		assertMode(t, s.Path(a.Entry.ID), 0600)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCopyRecoveryAndSnapshotBoundary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	store := storeFor(t, filepath.Join(dir, "library"))
	a, b := fixedChange("1", "one"), fixedChange("2", "two")
	mustApply(t, store, a, b)
	var l Lease
	if err := store.withSession(func(tx *session) error {
		var err error
		l, err = tx.CreateCopy("run", a.Entry.ID, a.Data)
		if err != nil {
			return err
		}
		assertMode(t, l.Path, 0600)
		if err := createPrivateFile(l.Path+".next", b.Data); err != nil {
			return err
		}
		key, err := pathKey(l.Path+".next", 0600)
		if err != nil {
			return err
		}
		_, err = tx.db.Exec("UPDATE sessions SET next_entry=?,next_digest=?,next_key=?", b.Entry.ID, b.Entry.Digest, key)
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
	if err := store.withSession(func(tx *session) error {
		fresh, data, err := tx.ReadCopy(l.ID, l.Path)
		if err != nil || fresh.EntryID != b.Entry.ID || string(data) != "two" {
			t.Fatalf("after rename: %v", err)
		}
		if _, _, err := tx.ReadCopy(l.ID, store.Path(a.Entry.ID)); err == nil {
			t.Fatal("accepted substituted path")
		}
		return tx.Snapshot(snapshot, SnapshotLegacy)
	}); err != nil {
		t.Fatal(err)
	}
	if entries, err := ReadSnapshot(snapshot, SnapshotLegacy); err != nil || len(entries) != 2 {
		t.Fatalf("v1 snapshot: %v", err)
	}
	if err := store.WithCopies(func(tx Copies) error { return tx.CloseCopy(l) }); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, filepath.Dir(l.Path))
}
