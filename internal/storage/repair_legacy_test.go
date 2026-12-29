package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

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
