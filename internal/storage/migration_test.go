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

func legacyProbeStore(t *testing.T, version int) (Store, Change) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	s := storeFor(t, filepath.Join(home, "library"))
	c := fixedChange("1", "original")
	c.Entry.Group, c.Entry.Tags = "team", []string{"a", "b"}
	c.Entry.Source = model.Source{Kind: "file", Path: "source"}
	c.Entry.Probe = model.Probe{Time: time.Unix(1000, 0).UTC(), Status: "ok", Version: "v1"}
	requireOK(t, makePrivateDir(s.Root))
	requireOK(t, makePrivateDir(filepath.Join(s.Root, configDir)))
	db := filepath.Join(s.Root, dbName)
	requireOK(t, createPrivateFile(db, nil))
	requireOK(t, writeSnapshot(db, []model.Entry{c.Entry}, activeLayout(version)))
	requireOK(t, createPrivateFile(s.Path(c.Entry.ID), c.Data))
	return s, c
}

func assertActiveVersion(t *testing.T, s Store, version int) {
	t.Helper()
	db, err := openDB(filepath.Join(s.Root, dbName), "ro")
	requireOK(t, err)
	defer db.Close()
	requireOK(t, validateSchema(db, version))
}

// 在库边界核对迁前逻辑快照；归档压缩、校验和与回读由 backup 包验证。
func checkLegacySnapshot(t *testing.T, src SnapshotReader, stage RestoreStage, want Change) {
	t.Helper()
	requireFailure(t, src.Snapshot(stage.SnapshotPath(), SnapshotProbe), "legacy")
	requireOK(t, src.Snapshot(stage.SnapshotPath(), SnapshotLegacy))
	entries, err := stage.ReadEntries(SnapshotLegacy)
	requireOK(t, err)
	if !reflect.DeepEqual(entries, []model.Entry{want.Entry}) {
		t.Fatal("wrong pre-migration inventory")
	}
	data, err := src.Read(entries[0])
	requireOK(t, err)
	if !bytes.Equal(data, want.Data) {
		t.Fatal("wrong pre-migration config")
	}
}

func TestMigrationBackupPathSameSecond(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 24, 9, 8, 7, 0, time.UTC)
	base := filepath.Join(dir, "pre-migration-v2-20261224-090807")
	first, err := migrationBackupPath(dir, 2, now)
	requireOK(t, err)
	if first != base+".tgz" {
		t.Fatal("unexpected initial migration backup name")
	}
	requireOK(t, createPrivateFile(first, []byte("previous backup")))
	// 悬空软链也占用名称，不能跟随或替换。
	link := base + "-1.tgz"
	requireOK(t, os.Symlink("missing", link))
	retry, err := migrationBackupPath(dir, 2, now)
	requireOK(t, err)
	if retry != base+"-2.tgz" {
		t.Fatal("same-second retry did not select the first available suffix")
	}
	requireOK(t, createPrivateFile(retry, []byte("new backup")))
	assertRepairBytes(t, first, "previous backup")
	assertRepairBytes(t, retry, "new backup")
	if dest, err := os.Readlink(link); err != nil || dest != "missing" {
		t.Fatal("existing link changed")
	}
	if _, err := migrationBackupPath(first, 2, now); err == nil {
		t.Fatal("ignored lookup error on non-directory parent")
	}
}

func TestMigrateLegacyProbeHistory(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			s, c := legacyProbeStore(t, version)
			updated := replacement(c, "external edit")
			path := s.Path(c.Entry.ID)
			requireOK(t, os.WriteFile(path, updated.Data, 0600))
			blocked := func(*session) error { t.Fatal("exposed incomplete migration"); return nil }
			requireFailure(t, s.withSession(blocked), "verified migration backup")
			requireFailure(t, s.CheckRestoreTarget(), "not empty")
			assertMissing(t, filepath.Join(s.Root, "backups"))
			calls := 0
			failure := errors.New("injected backup verification failure")
			s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, output string) error {
				calls++
				if ok, _ := filepath.Match(fmt.Sprintf("pre-migration-v%d-????????-??????.tgz", version), filepath.Base(output)); !ok {
					t.Fatal("wrong migration backup name")
				}
				checkLegacySnapshot(t, src, stage, updated)
				switch calls {
				case 1:
					return failure
				case 2:
					return os.WriteFile(path, []byte("changed again"), 0600)
				}
				return nil
			}
			if !errors.Is(s.withSession(blocked), failure) {
				t.Fatal("ignored migration backup failure")
			}
			assertActiveVersion(t, s, version)
			assertRepairState(t, s, c.Entry, string(updated.Data))
			requireFailure(t, s.withSession(blocked), "digest mismatch")
			assertActiveVersion(t, s, version)
			assertRepairState(t, s, c.Entry, "changed again")
			requireOK(t, os.WriteFile(path, updated.Data, 0600))
			requireOK(t, s.withSession(func(tx *session) error {
				assertSession(t, tx, updated)
				var outcome any
				requireOK(t, tx.db.QueryRow("SELECT probe_success FROM entries").Scan(&outcome))
				if outcome != nil {
					t.Fatal("derived a probe outcome from service history")
				}
				return nil
			}))
			assertActiveVersion(t, s, 3)
			assertRepairState(t, s, updated.Entry, string(updated.Data))
			if calls != 3 {
				t.Fatal("unexpected migration attempt count")
			}
		})
	}
}

func TestMigrationRechecksInventoryAfterBackup(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			s, c := legacyProbeStore(t, version)
			updated := replacement(c, "external edit")
			requireOK(t, os.WriteFile(s.Path(c.Entry.ID), updated.Data, 0600))
			extra := fixedChange("2", "untracked")
			path := s.Path(extra.Entry.ID)
			calls := 0
			s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
				calls++
				_, err := src.SnapshotInventory()
				requireOK(t, err)
				checkLegacySnapshot(t, src, stage, updated)
				// 归档已回读，其他进程在升级前放入未登记的 YAML。
				if calls == 1 {
					return createPrivateFile(path, extra.Data)
				}
				return nil
			}
			err := s.withSession(func(*session) error { t.Fatal("upgraded with an untracked config"); return nil })
			requireFailure(t, err, "directory entries and credential files do not match")
			assertActiveVersion(t, s, version)
			assertRepairState(t, s, c.Entry, string(updated.Data))
			assertRepairBytes(t, path, string(extra.Data))

			moved := filepath.Join(t.TempDir(), "untracked.yaml")
			requireOK(t, os.Rename(path, moved))
			requireOK(t, s.withSession(func(tx *session) error {
				assertSession(t, tx, updated)
				return checkSchema(tx.db)
			}))
			if calls != 2 {
				t.Fatal("retry did not verify a fresh backup")
			}
			assertRepairBytes(t, moved, string(extra.Data))
		})
	}
}

func TestMigrationCommitFailurePreservesV2Digest(t *testing.T) {
	s, c := legacyProbeStore(t, 2)
	changed := replacement(c, "edited")
	requireOK(t, os.WriteFile(s.Path(c.Entry.ID), changed.Data, 0600))
	requireOK(t, s.WithLock(func() error {
		blockUpgradeCommit(t, filepath.Join(s.Root, dbName), 2, changed.Entry)
		return nil
	}))
	assertActiveVersion(t, s, 2)
	assertRepairState(t, s, c.Entry, string(changed.Data))
	s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
		checkLegacySnapshot(t, src, stage, changed)
		return nil
	}
	requireOK(t, s.withSession(func(tx *session) error {
		assertSession(t, tx, changed)
		return checkSchema(tx.db)
	}))
}

func TestMigrationWaitsForLiveCopies(t *testing.T) {
	s, c := legacyProbeStore(t, 2)
	var lease Lease
	// 模拟旧程序持有的真实副本及其登记；先让 owner 退出，waiter 仍然存活。
	requireOK(t, s.withRepair(func(tx *session) error {
		var err error
		lease, err = tx.CreateCopy("run", c.Entry.ID, c.Data)
		requireOK(t, err)
		return tx.SetCopyOwner(lease, 2147483647)
	}))
	called := false
	s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
		called = true
		checkLegacySnapshot(t, src, stage, c)
		return nil
	}
	requireFailure(t, s.withSession(func(*session) error { t.Fatal("migrated live session"); return nil }), "active sessions")
	if called {
		t.Fatal("started backup with a live session")
	}
	assertMissing(t, filepath.Join(s.Root, "backups"))
	assertActiveVersion(t, s, 2)
	assertRepairBytes(t, lease.Path, string(c.Data))
	requireOK(t, s.withRepair(func(tx *session) error {
		if n, err := tx.CopyReferences(c.Entry.ID); err != nil || n != 1 {
			t.Fatal("lost active lease")
		}
		_, err := tx.db.Exec("UPDATE sessions SET waiter=2147483647")
		return err
	}))
	requireOK(t, s.withSession(func(tx *session) error {
		assertSession(t, tx, c)
		return tx.reapCopies()
	}))
	if !called {
		t.Fatal("skipped migration backup")
	}
	assertMissing(t, lease.Path)
	assertActiveVersion(t, s, 3)
}

func TestMigrationRecoversBeforeBackup(t *testing.T) {
	for _, version := range []int{1, 2} {
		for _, committed := range []bool{false, true} {
			t.Run(fmt.Sprintf("v%d/committed=%t", version, committed), func(t *testing.T) {
				s, c := legacyProbeStore(t, version)
				changed := replacement(c, "replacement")
				path := s.Path(c.Entry.ID)
				requireOK(t, s.withRepair(func(tx *session) error {
					sqlTx, err := tx.db.Begin()
					requireOK(t, err)
					defer sqlTx.Rollback()
					m, err := tx.stage(sqlTx, []Change{changed}, nil)
					requireOK(t, err)
					_, err = sqlTx.Exec("UPDATE storage_state SET token=? WHERE singleton=1", m.Token)
					requireOK(t, err)
					requireOK(t, tx.install(m, true))
					if !committed {
						return sqlTx.Rollback()
					}
					requireOK(t, sqlTx.Commit())
					return os.WriteFile(path, c.Data, 0600)
				}))
				want := c
				if committed {
					want = changed
				}
				calls := 0
				s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
					calls++
					assertMissing(t, filepath.Join(s.Root, transactionDir))
					assertActiveVersion(t, s, version)
					checkLegacySnapshot(t, src, stage, want)
					return nil
				}
				requireOK(t, s.withSession(func(tx *session) error { assertSession(t, tx, want); return checkSchema(tx.db) }))
				if calls != 1 {
					t.Fatal("expected one verified backup after recovery")
				}
			})
		}
	}
}

func TestRepairV2KeepsOriginalSchema(t *testing.T) {
	s, target := repairFixture(t, 2)
	requireOK(t, s.Repair(target, []byte(repairedConfig)))
	assertActiveVersion(t, s, 2)
	assertRepairBytes(t, target.BackupPath, brokenConfig)
	want := target.Entry
	want.Probe = model.Probe{}
	assertRepairState(t, s, want, repairedConfig)
	requireFailure(t, s.withSession(func(*session) error { t.Fatal("skipped migration"); return nil }), "verified migration backup")
	assertActiveVersion(t, s, 2)
}
