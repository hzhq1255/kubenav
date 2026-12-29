package storage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

const brokenConfig = "token: fake-original-secret\ncontexts: [\n"
const repairedConfig = `apiVersion: v1
kind: Config
current-context: context
contexts:
- name: context
  context: {cluster: demo, user: demo}
clusters:
- name: demo
  cluster: {server: https://example.invalid}
users:
- name: demo
  user: {token: fake-new-secret}
`

func repairFixture(t *testing.T, version int) (Store, RepairTarget) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	s := storeFor(t, filepath.Join(home, "library"))
	c := fixedChange("1", repairedConfig)
	c.Entry.Group, c.Entry.Description, c.Entry.Tags = "team", "desc", []string{"tag"}
	c.Entry.Source = model.Source{Kind: "ssh", Locator: "example.invalid", Path: "config"}
	c.Entry.Probe = model.Probe{Time: time.Unix(1000, 0).UTC(), Status: "ok", Version: "v1"}
	path := s.Path(c.Entry.ID)
	if version < schemaVersion {
		requireOK(t, makePrivateDir(s.Root))
		requireOK(t, makePrivateDir(filepath.Dir(path)))
		db := filepath.Join(s.Root, dbName)
		requireOK(t, createPrivateFile(db, nil))
		requireOK(t, writeSnapshot(db, []model.Entry{c.Entry}, activeLayout(version)))
	} else {
		c.Entry.Probe.Outcome = model.ProbeFailed
		mustApply(t, s, c)
	}
	requireOK(t, os.WriteFile(path, []byte(brokenConfig), 0600))
	target, raw, err := s.PrepareRepair(c.Entry.ID)
	requireOK(t, err)
	if !reflect.DeepEqual(target.Entry, c.Entry) || string(raw) != brokenConfig || target.DiskDigest != Digest(raw) {
		t.Fatal("preview did not preserve both original states")
	}
	assertMissing(t, filepath.Join(s.Root, "backups"))
	return s, target
}

func assertRepairBytes(t *testing.T, path, want string) {
	t.Helper()
	assertMode(t, path, 0600)
	got, err := os.ReadFile(path)
	requireOK(t, err)
	if !bytes.Equal(got, []byte(want)) {
		t.Fatal("unexpected file contents")
	}
}

func assertRepairState(t *testing.T, s Store, want model.Entry, contents string) {
	t.Helper()
	entries, err := s.LookupEntries()
	requireOK(t, err)
	if !reflect.DeepEqual(entries, []model.Entry{want}) {
		t.Fatal("unexpected catalog after repair")
	}
	assertRepairBytes(t, s.Path(want.ID), contents)
}

func TestRepairPreservesOriginal(t *testing.T) {
	s, target := repairFixture(t, schemaVersion)
	path := s.Path(target.Entry.ID)
	link := filepath.Join(t.TempDir(), "config")
	requireOK(t, os.Symlink(path, link))
	// 普通更新仍按目录摘要拒绝，修复允许候选恢复到原目录摘要。
	requireFailure(t, s.withSession(func(tx *session) error {
		return tx.Apply([]Change{{Entry: target.Entry, Data: []byte(repairedConfig)}})
	}), "digest mismatch")
	assertRepairState(t, s, target.Entry, brokenConfig)
	requireOK(t, s.Repair(target, []byte(repairedConfig)))
	want := target.Entry
	want.Probe = model.Probe{}
	assertRepairState(t, s, want, repairedConfig)
	assertMode(t, filepath.Dir(target.BackupPath), os.ModeDir|0700)
	assertRepairBytes(t, target.BackupPath, brokenConfig)
	got, err := os.Readlink(link)
	requireOK(t, err)
	if got != path {
		t.Fatal("default link changed")
	}
}

func TestRepairRejectsStaleOrUnsafeTarget(t *testing.T) {
	for _, kind := range []string{"disk", "catalog", "context", "source", "metadata", "missing", "symlink", "directory", "permissions", "oversize", "collision", "backup link", "backup mode", "forged path", "empty candidate", "large candidate"} {
		t.Run(kind, func(t *testing.T) {
			s, target := repairFixture(t, schemaVersion)
			want := target.Entry
			path := s.Path(want.ID)
			dir := filepath.Dir(target.BackupPath)
			contents := brokenConfig
			candidate := []byte(repairedConfig)
			unsafe := false
			switch kind {
			case "disk":
				contents += "# another writer\n"
				requireOK(t, os.WriteFile(path, []byte(contents), 0600))
			case "catalog":
				// 只改变目录摘要，磁盘字节仍和预览完全一致。
				want.Digest = Digest([]byte("another catalog"))
				requireOK(t, s.withSession(func(tx *session) error { _, err := tx.db.Exec("UPDATE entries SET digest=?", want.Digest); return err }))
			case "context", "source", "metadata":
				switch kind {
				case "context":
					want.Context = "other"
				case "source":
					want.Source.Path = "other"
				case "metadata":
					want.Group = "other"
				}
				mustApply(t, s, Change{Entry: want})
			case "missing", "symlink", "directory", "permissions", "oversize":
				unsafe = true
				switch kind {
				case "permissions":
					requireOK(t, os.Chmod(path, 0644))
				case "oversize":
					requireOK(t, os.Truncate(path, maxConfigBytes+1))
				default:
					requireOK(t, os.Remove(path))
					if kind == "directory" {
						requireOK(t, os.Mkdir(path, 0700))
					}
					if kind == "symlink" {
						other := filepath.Join(t.TempDir(), "external")
						requireOK(t, createPrivateFile(other, []byte(contents)))
						requireOK(t, os.Symlink(other, path))
					}
				}
				_, _, err := s.PrepareRepair(want.ID)
				requireFailure(t, err, "")
			case "collision":
				requireOK(t, makePrivateDir(dir))
				requireOK(t, createPrivateFile(target.BackupPath, []byte("foreign")))
			case "backup link":
				requireOK(t, os.Symlink(t.TempDir(), dir))
			case "backup mode":
				requireOK(t, makePrivateDir(dir))
				requireOK(t, os.Chmod(dir, 0755))
			case "forged path":
				target.BackupPath = filepath.Join(t.TempDir(), "wrong")
			case "empty candidate":
				candidate = nil
			case "large candidate":
				candidate = make([]byte, maxConfigBytes+1)
			}
			before, _ := os.Lstat(path)
			err := s.Repair(target, candidate)
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatal("repair accepted unsafe state or exposed credentials")
			}
			if kind == "collision" {
				assertRepairBytes(t, target.BackupPath, "foreign")
			} else {
				assertMissing(t, target.BackupPath)
			}
			if unsafe {
				if before == nil {
					assertMissing(t, path)
					return
				}
				after, err := os.Lstat(path)
				requireOK(t, err)
				if !os.SameFile(before, after) || before.Mode() != after.Mode() || before.Size() != after.Size() {
					t.Fatal("unsafe original replaced")
				}
				return
			}
			assertRepairState(t, s, want, contents)
		})
	}
}

func TestRepairV1RejectsCorruptDatabase(t *testing.T) {
	checkCorruptLegacyRepair(t, 1)
}

func TestRepairV2RejectsCorruptDatabase(t *testing.T) {
	checkCorruptLegacyRepair(t, 2)
}

func checkCorruptLegacyRepair(t *testing.T, version int) {
	for _, phase := range []string{"preview", "commit"} {
		t.Run(phase, func(t *testing.T) {
			s, target := repairFixture(t, version)
			path := filepath.Join(s.Root, dbName)
			before, err := os.ReadFile(path)
			requireOK(t, err)
			// SQLite 文件头偏移 36 的四字节大端空闲页计数与实际链表不符，条目仍可读。
			before[39] ^= 1
			requireOK(t, os.WriteFile(path, before, 0600))
			assertRepairState(t, s, target.Entry, brokenConfig)
			db, err := openDB(path, "ro")
			requireOK(t, err)
			var integrity string
			requireOK(t, db.QueryRow("PRAGMA integrity_check(1)").Scan(&integrity))
			requireOK(t, db.Close())
			if integrity == "ok" {
				t.Fatal("expected a corrupt database")
			}

			if phase == "preview" {
				_, _, err = s.PrepareRepair(target.Entry.ID)
			} else {
				err = s.Repair(target, []byte(repairedConfig))
			}
			requireFailure(t, err, "invalid library database integrity")
			assertMissing(t, filepath.Dir(target.BackupPath))
			assertMissing(t, filepath.Join(s.Root, transactionDir))
			assertRepairState(t, s, target.Entry, brokenConfig)
			after, err := os.ReadFile(path)
			requireOK(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("repair modified corrupt legacy database")
			}
		})
	}
}

func TestRepairV1IgnoresUnrelatedMissingConfig(t *testing.T) {
	s, target := repairFixture(t, 1)
	other := fixedChange("2", "missing")
	path := filepath.Join(s.Root, dbName)
	requireOK(t, os.Remove(path))
	requireOK(t, createPrivateFile(path, nil))
	requireOK(t, writeV1Snapshot(path, []model.Entry{target.Entry, other.Entry}))
	preview, _, err := s.PrepareRepair(target.Entry.ID)
	requireOK(t, err)
	requireOK(t, s.Repair(preview, []byte(repairedConfig)))
	assertRepairBytes(t, preview.BackupPath, brokenConfig)
	assertRepairBytes(t, s.Path(target.Entry.ID), repairedConfig)
	assertMissing(t, s.Path(other.Entry.ID))
	entries, err := ReadSnapshot(path, SnapshotLegacy)
	requireOK(t, err)
	want := target.Entry
	want.Probe = model.Probe{}
	if !reflect.DeepEqual(entries, []model.Entry{want, other.Entry}) {
		t.Fatal("unexpected v1 entries after targeted repair")
	}
}

func TestRepairV1RequiresMigrationAfterRepair(t *testing.T) {
	s, target := repairFixture(t, 1)
	db := filepath.Join(s.Root, dbName)
	checkV1 := func(want model.Entry) {
		t.Helper()
		entries, err := ReadSnapshot(db, SnapshotLegacy)
		requireOK(t, err)
		if !reflect.DeepEqual(entries, []model.Entry{want}) {
			t.Fatal("unexpected v1 catalog")
		}
	}
	blocked := func(*session) error { t.Fatal("bypassed migration"); return nil }
	requireFailure(t, s.withSession(blocked), "verified migration backup")
	dir := filepath.Dir(target.BackupPath)
	requireOK(t, createPrivateFile(dir, nil))
	requireFailure(t, s.Repair(target, []byte(repairedConfig)), "preserve")
	checkV1(target.Entry)
	assertRepairBytes(t, s.Path(target.Entry.ID), brokenConfig)
	requireOK(t, os.Remove(dir))
	requireOK(t, s.Repair(target, []byte(repairedConfig)))
	want := target.Entry
	want.Probe = model.Probe{}
	checkV1(want)
	requireFailure(t, s.withSession(blocked), "verified migration backup")
	backupErr := errors.New("injected migration backup failure")
	calls := 0
	s.MigrationBackup = func(src SnapshotReader, stage RestoreStage, _ string) error {
		calls++
		data, err := src.Read(want)
		requireOK(t, err)
		if string(data) != repairedConfig {
			t.Fatal("migration saw wrong bytes")
		}
		if calls == 1 {
			return backupErr
		}
		requireOK(t, src.Snapshot(stage.SnapshotPath(), SnapshotLegacy))
		entries, err := stage.ReadEntries(SnapshotLegacy)
		requireOK(t, err)
		if !reflect.DeepEqual(entries, []model.Entry{want}) {
			t.Fatal("wrong migration snapshot")
		}
		return nil
	}
	if !errors.Is(s.withSession(blocked), backupErr) {
		t.Fatal("missing migration failure")
	}
	checkV1(want)
	requireOK(t, s.withSession(func(tx *session) error { return checkSchema(tx.db) }))
	if calls != 2 {
		t.Fatal("migration backup not retried")
	}
	assertRepairState(t, s, want, repairedConfig)
	assertRepairBytes(t, target.BackupPath, brokenConfig)
}

func TestRepairInterruptedTransaction(t *testing.T) {
	for _, version := range []int{1, 2, 3} {
		for _, phase := range []string{"install failure", "before commit", "after commit"} {
			t.Run(fmt.Sprintf("v%d/%s", version, phase), func(t *testing.T) {
				s, target := repairFixture(t, version)
				path := s.Path(target.Entry.ID)
				candidate := repairedConfig + "# changed\n"
				updated := target.Entry
				updated.Probe = model.Probe{}
				updated.Digest = Digest([]byte(candidate))
				requireOK(t, s.withLock(func(s Store) error {
					return s.lockedSession(openRepair, func(tx *session) error {
						// 模拟提交结果不明后的重新连接，须按当前版本校验。
						requireOK(t, tx.reopenAfterCommit())
						sqlTx, err := tx.db.Begin()
						requireOK(t, err)
						defer sqlTx.Rollback()
						m, err := tx.stage(sqlTx, []Change{{Entry: updated, Data: []byte(candidate)}}, &target)
						requireOK(t, err)
						assertRepairBytes(t, target.BackupPath, brokenConfig)
						assertRepairBytes(t, path, brokenConfig)
						if phase == "install failure" {
							requireOK(t, os.Remove(filepath.Join(tx.transactionPath(), updated.ID+".new")))
							if !errors.Is(tx.commit(sqlTx, m), os.ErrNotExist) {
								t.Fatal("missing staging failure")
							}
							return nil
						}
						_, err = sqlTx.Exec("UPDATE storage_state SET token = ? WHERE singleton = 1", m.Token)
						requireOK(t, err)
						requireOK(t, tx.install(m, true))
						assertRepairBytes(t, path, candidate)
						// 留下已发布的事务清单，重开时按数据库标识恢复。
						if phase == "after commit" {
							requireOK(t, sqlTx.Commit())
							// 故意恢复旧字节，让重做路径实际写入文件。
							return os.WriteFile(path, []byte(brokenConfig), 0600)
						}
						return sqlTx.Rollback()
					})
				}))
				_, _, err := s.PrepareRepair(updated.ID)
				requireOK(t, err)
				if phase == "after commit" {
					assertRepairState(t, s, updated, candidate)
				} else {
					assertRepairState(t, s, target.Entry, brokenConfig)
				}
				assertMissing(t, filepath.Join(s.Root, transactionDir))
				assertRepairBytes(t, target.BackupPath, brokenConfig)
			})
		}
	}
}

func TestRepairReadbackRejectsBadRescue(t *testing.T) {
	s, target := repairFixture(t, schemaVersion)
	// 传入截断内容，确认回读与预览摘要不一致时不能继续。
	requireFailure(t, s.saveRescue(target, []byte("truncated")), "digest mismatch")
	assertMissing(t, target.BackupPath)
	files, err := os.ReadDir(filepath.Dir(target.BackupPath))
	requireOK(t, err)
	if len(files) != 0 {
		t.Fatal("failed verification left a staged rescue")
	}
	assertRepairState(t, s, target.Entry, brokenConfig)
}

func TestRepairInterruptedRescueWrite(t *testing.T) {
	s, target := repairFixture(t, schemaVersion)
	// 只写入原件前缀，模拟中断后未执行回读、发布和清理的磁盘状态。
	prefix := brokenConfig[:len(brokenConfig)/2]
	tmp, err := s.stageRescue(target.BackupPath, []byte(prefix))
	requireOK(t, err)
	dir := filepath.Dir(target.BackupPath)
	if filepath.Dir(tmp) != dir || !strings.HasPrefix(filepath.Base(tmp), ".") || filepath.Ext(tmp) == configSuffix {
		t.Fatal("partial rescue exposed as a published config")
	}
	assertMode(t, dir, os.ModeDir|0700)
	assertRepairBytes(t, tmp, prefix)
	assertMissing(t, target.BackupPath)
	assertRepairState(t, s, target.Entry, brokenConfig)

	// 旧暂存名已占用，重试不能覆盖或清理它。重新预览后用新路径发布。
	if err := s.Repair(target, []byte(repairedConfig)); !errors.Is(err, os.ErrExist) {
		t.Fatal("staging collision was not rejected")
	}
	assertRepairState(t, s, target.Entry, brokenConfig)
	fresh, _, err := s.PrepareRepair(target.Entry.ID)
	requireOK(t, err)
	requireOK(t, s.Repair(fresh, []byte(repairedConfig)))
	assertRepairBytes(t, tmp, prefix)
	assertMissing(t, target.BackupPath)
	assertRepairBytes(t, fresh.BackupPath, brokenConfig)
	files, err := os.ReadDir(dir)
	requireOK(t, err)
	if len(files) != 2 {
		t.Fatal("successful repair left an extra staging file")
	}
}

func TestRepairConcurrentPlans(t *testing.T) {
	s, first := repairFixture(t, schemaVersion)
	second, _, err := s.PrepareRepair(first.Entry.ID)
	requireOK(t, err)
	results := make(chan error, 1)
	go func() { results <- s.Repair(first, []byte(repairedConfig)) }()
	other := repairedConfig + "# second\n"
	secondErr := s.Repair(second, []byte(other))
	firstErr := <-results
	if (firstErr == nil) == (secondErr == nil) {
		t.Fatal("expected exactly one successful repair")
	}
	win, lose, config := first, second, repairedConfig
	if secondErr == nil {
		win, lose, config = second, first, other
	}
	want := first.Entry
	want.Probe = model.Probe{}
	want.Digest = Digest([]byte(config))
	assertRepairState(t, s, want, config)
	assertRepairBytes(t, win.BackupPath, brokenConfig)
	assertMissing(t, lose.BackupPath)
}
