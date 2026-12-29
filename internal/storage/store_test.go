package storage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestStorageLifecycle(t *testing.T) {
	parent := t.TempDir()
	s := storeFor(t, filepath.Join(parent, "new", "library"))
	assertMissing(t, filepath.Dir(s.Root))
	empty := filepath.Join(parent, "empty.db")
	if err := s.withSession(func(tx *session) error {
		entries, err := tx.List()
		if err != nil || len(entries) != 0 {
			return fmt.Errorf("empty list: %+v, %w", entries, err)
		}
		return tx.Snapshot(empty, SnapshotLegacy)
	}); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, s.Root)
	assertMode(t, filepath.Dir(s.Root), os.ModeDir|0700)
	assertMode(t, s.Root+".lock", 0600)
	assertMode(t, empty, 0600)
	if entries, err := ReadSnapshot(empty, SnapshotLegacy); err != nil || len(entries) != 0 {
		t.Fatalf("empty snapshot: %+v, %v", entries, err)
	}

	a := changeFor(t, "first")
	a.Entry.Group = "group"
	a.Entry.Description = "some description"
	a.Entry.Tags = []string{"a", "b"}
	a.Entry.Source = model.Source{Kind: "ssh", Locator: "host", Path: "/remote/config"}
	a.Entry.Probe = model.Probe{Time: time.Date(2025, 1, 2, 3, 4, 5, 6, time.UTC), Status: "ok", Version: "v1"}
	b := changeFor(t, "second")
	mustApply(t, s, a, b)
	assertMode(t, s.Root, os.ModeDir|0700)
	assertMode(t, filepath.Join(s.Root, configDir), os.ModeDir|0700)
	assertMode(t, filepath.Join(s.Root, dbName), 0600)
	assertMode(t, s.Path(a.Entry.ID), 0600)
	if s.Path("../../outside") != "" || len(a.Entry.ID) != 32 || a.Entry.ID == b.Entry.ID {
		t.Fatal("invalid ID handling")
	}
	before, err := os.Stat(s.Path(a.Entry.ID))
	if err != nil {
		t.Fatal(err)
	}
	a.Entry.Name = "renamed"
	metadataOnly := Change{Entry: a.Entry}
	mustApply(t, s, metadataOnly, Change{Entry: model.Entry{ID: b.Entry.ID}, Delete: true})
	after, err := os.Stat(s.Path(a.Entry.ID))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("metadata-only change replaced config: %v", err)
	}
	assertMissing(t, s.Path(b.Entry.ID))
	snapshot := filepath.Join(parent, "backup?with a name.db")
	if err := s.withSession(func(tx *session) error {
		data, err := tx.Read(a.Entry)
		if err != nil || !bytes.Equal(data, a.Data) {
			return fmt.Errorf("config changed unexpectedly: %w", err)
		}
		return tx.Snapshot(snapshot, SnapshotLegacy)
	}); err != nil {
		t.Fatal(err)
	}
	assertMode(t, snapshot, 0600)
	if rows, err := ReadSnapshot(snapshot, SnapshotLegacy); err != nil || !reflect.DeepEqual(rows, []model.Entry{a.Entry}) {
		t.Fatalf("snapshot rows: %+v, %v", rows, err)
	}
}

func TestStorageRejectsBadFilesAndSnapshots(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := changeFor(t, "secret synthetic config")
	mustApply(t, s, a)
	path := s.Path(a.Entry.ID)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	read := func(tx *session) error {
		_, err := tx.Read(a.Entry)
		return err
	}
	if err := s.withSession(read); err == nil {
		t.Fatal("nonprivate config accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.withSession(read); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	for _, query := range []string{
		"UPDATE entries SET id = '../unsafe'",
		"UPDATE entries SET digest = 'invalid'",
		"UPDATE entries SET name = ''",
		`UPDATE entries SET tags = '[null]'`,
		"UPDATE entries SET probe_time = 'not a time'",
		"UPDATE storage_state SET token = 'invalid'",
		"PRAGMA user_version = 999",
		"CREATE VIEW unexpected AS SELECT * FROM entries",
	} {
		t.Run(query, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "backup.db")
			if err := s.withSession(func(tx *session) error { return tx.Snapshot(path, SnapshotLegacy) }); err != nil {
				t.Fatal(err)
			}
			db, err := openDB(path, "rw")
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec(query)
			if err := errors.Join(err, db.Close()); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadSnapshot(path, SnapshotLegacy); err == nil {
				t.Fatal("accepted invalid SQLite snapshot")
			}
		})
	}
}

func TestIDForPathRequiresExactLibraryLayout(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	const id = "00000000000000000000000000000001"
	path := s.Path(id)
	if got := s.IDForPath(path); got != id {
		t.Fatalf("IDForPath(%q) = %q, want %q", path, got, id)
	}
	for _, invalid := range []string{
		"", filepath.Base(path), path + ".bak",
		filepath.Join(s.Root, filepath.Base(path)),
		filepath.Join(s.Root, configDir, "invalid.yaml"),
		filepath.Join(s.Root, configDir) + "/../" + configDir + "/" + filepath.Base(path),
	} {
		if got := s.IDForPath(invalid); got != "" {
			t.Errorf("IDForPath(%q) = %q, want empty", invalid, got)
		}
	}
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
