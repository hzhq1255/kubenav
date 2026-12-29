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
