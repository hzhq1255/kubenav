package storage

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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
