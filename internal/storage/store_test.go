package storage

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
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

func TestStorageSnapshotAndWriterShareLock(t *testing.T) {
	parent := t.TempDir()
	s := storeFor(t, filepath.Join(parent, "library"))
	alias := filepath.Join(t.TempDir(), "linked-parent")
	if err := os.Symlink(parent, alias); err != nil {
		t.Fatal(err)
	}
	writerStore := storeFor(t, filepath.Join(alias, "library"))
	a := changeFor(t, "before backup")
	mustApply(t, s, a)
	updated := replacement(a, "after backup")
	done := make(chan error, 1)
	snapshot := filepath.Join(parent, "backup.db")
	if err := s.withSession(func(tx *session) error {
		lock, err := os.Open(writerStore.Root + ".lock")
		if err != nil {
			return err
		}
		defer lock.Close()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
			return fmt.Errorf("snapshot did not hold the writer's lock: %v", err)
		}
		go func() {
			done <- writerStore.withSession(func(other *session) error { return other.Apply([]Change{updated}) })
		}()
		return tx.Snapshot(snapshot, SnapshotLegacy)
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if entries, err := ReadSnapshot(snapshot, SnapshotLegacy); err != nil || !reflect.DeepEqual(entries, []model.Entry{a.Entry}) {
		t.Fatalf("snapshot was not isolated from the writer: %+v, %v", entries, err)
	}
	if err := s.withSession(func(tx *session) error {
		assertSession(t, tx, updated)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStorageRollsBackAfterFileOperation(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a, b := changeFor(t, "old A"), changeFor(t, "old B")
	mustApply(t, s, a, b)
	newB := replacement(b, "new B")
	if err := s.withSession(func(tx *session) error {
		sqlTx, err := tx.db.Begin()
		if err != nil {
			return err
		}
		defer sqlTx.Rollback()
		// 第一项是删除。移除 B 的暂存替换文件，使第二项在写入正式路径时失败。
		m, err := tx.stage(sqlTx, []Change{{Entry: model.Entry{ID: a.Entry.ID}, Delete: true}, newB}, nil)
		if err != nil {
			return err
		}
		if err := os.Remove(filepath.Join(tx.transactionPath(), b.Entry.ID+".new")); err != nil {
			return err
		}
		if err := tx.commit(sqlTx, m); !errors.Is(err, os.ErrNotExist) || tx.err != nil {
			return fmt.Errorf("expected recoverable staged file failure: %v", err)
		}
		assertSession(t, tx, a, b)
		assertMissing(t, tx.transactionPath())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// 限制测试连接可分配的页数，触发真实 SQLITE_FULL，不占满宿主磁盘。
func TestStorageFullAndRetry(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := changeFor(t, "original")
	mustApply(t, s, a)
	update := replacement(a, "updated")
	update.Entry.Description = strings.Repeat("x", 32768)
	if err := update.Entry.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := s.withSession(func(tx *session) error {
		if _, err := tx.db.Exec("PRAGMA max_page_count = 1"); err != nil {
			return err
		}
		err := tx.Apply([]Change{update})
		var code interface{ Code() int }
		if !errors.As(err, &code) || code.Code() != 13 {
			t.Fatalf("expected SQLITE_FULL, got %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// 重新打开连接，确认恢复可重复，再重试原操作。
	check := func(want Change) {
		t.Helper()
		if err := s.withSession(func(tx *session) error {
			assertSession(t, tx, want)
			assertMissing(t, tx.transactionPath())
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(a)
	check(a)
	mustApply(t, s, update)
	check(update)
}

func TestStorageCommitFailureRollsBack(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	a := changeFor(t, "old bytes")
	mustApply(t, s, a)
	if err := s.withSession(func(tx *session) error {
		// 另一连接中的 SQLite 读事务允许写事务暂存元数据，但会阻止它提交。
		u := url.URL{Scheme: "file", Path: filepath.Join(s.Root, dbName), RawQuery: "mode=ro"}
		other, err := sql.Open("sqlite", u.String())
		if err != nil {
			return err
		}
		defer other.Close()
		reader, err := other.Begin()
		if err != nil {
			return err
		}
		defer reader.Rollback()
		var count int
		if err := reader.QueryRow("SELECT count(*) FROM entries").Scan(&count); err != nil {
			return err
		}
		if _, err := tx.db.Exec("PRAGMA busy_timeout = 1"); err != nil {
			return err
		}
		prior := tx.db
		err = tx.Apply([]Change{replacement(a, "new bytes")})
		if err == nil || !strings.Contains(err.Error(), "database is locked") || tx.err != nil || tx.db == prior {
			return fmt.Errorf("expected recoverable SQLite commit failure and DB reopen: %v", err)
		}
		assertSession(t, tx, a)
		assertMissing(t, tx.transactionPath())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStorageCrashRecovery(t *testing.T) {
	for _, phase := range []string{"partial", "committed", "external-edit", "unknown-token"} {
		t.Run(phase, func(t *testing.T) {
			s := storeFor(t, filepath.Join(t.TempDir(), "library"))
			a := fixedChange("1", "old A")
			b := fixedChange("2", "old B")
			mustApply(t, s, a, b)
			cmd := exec.Command(os.Args[0], "-test.run=^TestStorageCrashWorker$")
			cmd.Env = append(os.Environ(), "KSWITCH_TEST_CRASH_ROOT="+s.Root, "KSWITCH_TEST_CRASH_PHASE="+phase)
			var exit *exec.ExitError
			if out, err := cmd.CombinedOutput(); !errors.As(err, &exit) || exit.ExitCode() != 46 {
				t.Fatalf("crash worker: %v: %s", err, out)
			}
			if phase == "external-edit" || phase == "unknown-token" {
				called := false
				err := s.withSession(func(*session) error { called = true; return nil })
				if err == nil || called {
					t.Fatal("exposed a library with an unrecognized recovery state")
				}
				assertMode(t, filepath.Join(s.Root, transactionDir, manifestName), 0600)
				if phase == "external-edit" {
					data, err := os.ReadFile(s.Path(a.Entry.ID))
					if err != nil || string(data) != "outside change" {
						t.Fatalf("external edit overwritten: %q, %v", data, err)
					}
					for suffix, want := range map[string]string{".old": "old A", ".new": "new A"} {
						data, err := os.ReadFile(filepath.Join(s.Root, transactionDir, a.Entry.ID+suffix))
						if err != nil || string(data) != want {
							t.Fatalf("staged data shared a live inode: %q, %v", data, err)
						}
					}
				}
				return
			}
			if phase == "committed" {
				a, b = replacement(a, "new A"), replacement(b, "new B")
			}
			if err := s.withSession(func(tx *session) error {
				assertSession(t, tx, a, b)
				assertMissing(t, tx.transactionPath())
				assertMissing(t, filepath.Join(s.Root, retiredDir))
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStorageCrashWorker(t *testing.T) {
	root := os.Getenv("KSWITCH_TEST_CRASH_ROOT")
	if root == "" {
		t.Skip("subprocess helper")
	}
	phase := os.Getenv("KSWITCH_TEST_CRASH_PHASE")
	s := storeFor(t, root)
	a := fixedChange("1", "old A")
	b := fixedChange("2", "old B")
	err := s.withSession(func(tx *session) error {
		sqlTx, err := tx.db.Begin()
		if err != nil {
			return err
		}
		defer sqlTx.Rollback()
		// 替换期间保留旧文件描述符，验证通过旧描述符写入不会修改暂存的原副本或替换后的文件。
		old, err := os.OpenFile(s.Path(a.Entry.ID), os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer old.Close()
		m, err := tx.stage(sqlTx, []Change{replacement(a, "new A"), replacement(b, "new B")}, nil)
		if err != nil {
			return err
		}
		token := m.Token
		if phase == "unknown-token" {
			token = strings.Repeat("f", 32)
		}
		if _, err := sqlTx.Exec("UPDATE storage_state SET token = ? WHERE singleton = 1", token); err != nil {
			return err
		}
		switch phase {
		case "partial", "external-edit":
			partial := m
			partial.Files = partial.Files[:1]
			if err := tx.install(partial, true); err != nil {
				return err
			}
			if phase == "external-edit" {
				if _, err := old.WriteAt([]byte("changed old live inode"), 0); err != nil {
					return err
				}
				if err := os.WriteFile(s.Path(a.Entry.ID), []byte("outside change"), 0600); err != nil {
					return err
				}
			}
		case "committed", "unknown-token":
			if err := tx.install(m, true); err != nil {
				return err
			}
			if err := sqlTx.Commit(); err != nil {
				return err
			}
			if phase == "committed" {
				// 注入故障：让重做流程看到可识别的旧配置，确保测试实际执行写入，不只是空操作。
				if err := os.WriteFile(s.Path(b.Entry.ID), b.Data, 0600); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unknown crash test phase: %s", phase)
		}
		// 直接退出，不执行会话清理、关闭 SQLite 或回滚 SQL 事务。
		os.Exit(46)
		return nil
	})
	t.Fatalf("worker did not reach simulated crash: %v", err)
}

func writeV1Snapshot(path string, entries []model.Entry) error {
	return writeSnapshot(path, entries, activeLayout(1))
}

func storeFor(t testing.TB, path string) Store {
	t.Helper()
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func changeFor(t testing.TB, contents string) Change {
	t.Helper()
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	return Change{Entry: model.Entry{ID: id, Digest: Digest([]byte(contents)), Name: "name", Context: "context"}, Data: []byte(contents)}
}

func fixedChange(digit, contents string) Change {
	return Change{Entry: model.Entry{ID: strings.Repeat(digit, 32), Digest: Digest([]byte(contents)), Name: "name", Context: "context"}, Data: []byte(contents)}
}

func replacement(c Change, contents string) Change {
	c.Data = []byte(contents)
	c.Entry.Digest = Digest(c.Data)
	return c
}

func mustApply(t testing.TB, s Store, changes ...Change) {
	t.Helper()
	if err := s.withSession(func(tx *session) error { return tx.Apply(changes) }); err != nil {
		t.Fatal(err)
	}
}

func assertSession(t *testing.T, tx *session, changes ...Change) {
	t.Helper()
	entries, err := tx.List()
	if err != nil || len(entries) != len(changes) {
		t.Fatalf("list entries: %+v, %v", entries, err)
	}
	listed := make(map[string]model.Entry, len(entries))
	for _, entry := range entries {
		listed[entry.ID] = entry
	}
	for _, c := range changes {
		if !reflect.DeepEqual(listed[c.Entry.ID], c.Entry) {
			t.Fatalf("unexpected entry %+v, want %+v", listed[c.Entry.ID], c.Entry)
		}
		data, err := tx.Read(c.Entry)
		if err != nil || !bytes.Equal(data, c.Data) {
			t.Fatalf("unexpected config %q, want %q (%v)", data, c.Data, err)
		}
	}
}

func assertMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != mode {
		t.Fatalf("%s has mode %s, want %s", path, info.Mode(), mode)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s absent, got %v", path, err)
	}
}
