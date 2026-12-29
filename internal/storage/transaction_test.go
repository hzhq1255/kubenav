package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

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
