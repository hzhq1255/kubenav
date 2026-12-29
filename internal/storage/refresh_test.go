package storage

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func refreshChanges() (Change, Change) {
	old := fixedChange("1", "catalog version")
	old.Entry.Probe.Status = "available"
	refresh := NewRefreshChange(old.Entry, Digest([]byte("external edit")), []byte("source version"))
	return old, refresh
}

func refreshStore(t *testing.T) (Store, Change, Change) {
	t.Helper()
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	old, refresh := refreshChanges()
	mustApply(t, s, old)
	if err := os.WriteFile(s.Path(old.Entry.ID), []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	return s, old, refresh
}

// 回滚必须保留目录与外部修改的不同版本，不能先接管磁盘摘要。
func assertRefreshOriginal(t *testing.T, s Store, old Change) {
	t.Helper()
	if err := s.withSession(func(tx *session) error {
		entries, err := tx.List()
		if err != nil || len(entries) != 1 || !reflect.DeepEqual(entries[0], old.Entry) {
			t.Fatalf("目录记录或历史改变: %v", err)
		}
		data, err := tx.ReadCurrent(old.Entry)
		if err != nil || string(data) != "external edit" {
			t.Fatalf("外部修改未保留: %v", err)
		}
		assertMissing(t, tx.transactionPath())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestManagedRefreshPreconditions(t *testing.T) {
	s, old, refresh := refreshStore(t)
	stale := replacement(old, "stale catalog version")
	missing := fixedChange("2", "catalog version")
	for name, c := range map[string]Change{
		"ordinary":      replacement(old, "new version"),
		"stale-catalog": NewRefreshChange(stale.Entry, Digest([]byte("external edit")), refresh.Data),
		"stale-disk":    NewRefreshChange(old.Entry, Digest([]byte("earlier edit")), refresh.Data),
		"missing":       NewRefreshChange(missing.Entry, missing.Entry.Digest, refresh.Data),
		"invalid-disk":  NewRefreshChange(old.Entry, "", refresh.Data),
		"metadata":      refresh, "delete": refresh, "adopt": refresh, "retarget": refresh,
	} {
		t.Run(name, func(t *testing.T) {
			switch name {
			case "metadata", "delete", "adopt":
				c.Entry, c.Data = old.Entry, nil
				c.Delete, c.Adopt = name == "delete", name == "adopt"
				if c.Adopt {
					c.Entry.Digest = Digest([]byte("external edit"))
				}
			case "retarget":
				c.Entry.ID = missing.Entry.ID
			}
			if err := s.withSession(func(tx *session) error { return tx.Apply([]Change{c}) }); err == nil {
				t.Fatal("未拒绝不满足前置条件的写入")
			}
			assertRefreshOriginal(t, s, old)
			assertMissing(t, s.Path(missing.Entry.ID))
		})
	}
	mustApply(t, s, refresh)
	if err := s.withSession(func(tx *session) error { assertSession(t, tx, refresh); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestManagedRefreshCommitFailure(t *testing.T) {
	s, old, refresh := refreshStore(t)
	if err := s.withSession(func(tx *session) error {
		// 保持第二个连接的读事务，迫使文件安装后的 SQLite COMMIT 失败。
		other, err := openDB(filepath.Join(s.Root, dbName), "rw")
		if err != nil {
			return err
		}
		defer other.Close()
		reader, err := other.Begin()
		if err != nil {
			return err
		}
		defer reader.Rollback()
		if _, err := databaseToken(reader); err != nil {
			return err
		}
		if _, err := tx.db.Exec("PRAGMA busy_timeout = 1"); err != nil {
			return err
		}
		prior := tx.db
		err = tx.Apply([]Change{refresh})
		if err == nil || !strings.Contains(err.Error(), "database is locked") || tx.db == prior || tx.err != nil {
			t.Fatalf("预期 SQLite 提交失败并成功恢复: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	assertRefreshOriginal(t, s, old)
}

func TestManagedRefreshCrashRollback(t *testing.T) {
	const key = "KUBENAV_TEST_REFRESH_CRASH_ROOT"
	if root := os.Getenv(key); root != "" {
		s := storeFor(t, root)
		_, refresh := refreshChanges()
		err := s.withSession(func(tx *session) error {
			sqlTx, err := tx.db.Begin()
			if err != nil {
				return err
			}
			defer sqlTx.Rollback()
			m, err := tx.stage(sqlTx, []Change{refresh}, nil)
			if err != nil {
				return err
			}
			if _, err := sqlTx.Exec("UPDATE storage_state SET token = ? WHERE singleton = 1", m.Token); err != nil {
				return err
			}
			if err := tx.install(m, true); err != nil {
				return err
			}
			// 文件已发布、SQLite 尚未提交，模拟进程突然退出。
			os.Exit(46)
			return nil
		})
		t.Fatalf("未到达中断点: %v", err)
	}
	s, old, refresh := refreshStore(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestManagedRefreshCrashRollback$")
	cmd.Env = append(os.Environ(), key+"="+s.Root)
	var exit *exec.ExitError
	if out, err := cmd.CombinedOutput(); !errors.As(err, &exit) || exit.ExitCode() != 46 {
		t.Fatalf("worker: %v: %s", err, out)
	}
	if data, err := os.ReadFile(s.Path(old.Entry.ID)); err != nil || !bytes.Equal(data, refresh.Data) {
		t.Fatal("中断前未安装新文件")
	}
	assertRefreshOriginal(t, s, old)
	mustApply(t, s, refresh)
}
