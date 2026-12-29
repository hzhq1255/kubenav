package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestProbeOutcomeStorage(t *testing.T) {
	s := storeFor(t, filepath.Join(t.TempDir(), "library"))
	c := fixedChange("1", "synthetic")
	c.Entry.Probe = model.Probe{Time: time.Unix(1000, 0).UTC(), Status: "ok", Version: "v1"}
	mustApply(t, s, c)
	for _, test := range []struct {
		outcome model.ProbeOutcome
		value   any
	}{{model.ProbeUnknown, nil}, {model.ProbeFailed, int64(0)}, {model.ProbePassed, int64(1)}, {model.ProbeUnknown, nil}} {
		c.Entry.Probe.Outcome = test.outcome
		mustApply(t, s, Change{Entry: c.Entry})
		requireOK(t, s.withSession(func(tx *session) error {
			assertSession(t, tx, c)
			var stored any
			requireOK(t, tx.db.QueryRow("SELECT probe_success FROM entries").Scan(&stored))
			if stored != test.value {
				t.Fatalf("outcome %d stored as %v", test.outcome, stored)
			}
			return checkSchema(tx.db)
		}))
	}
	requireOK(t, s.withSession(func(tx *session) error {
		for _, invalid := range []int{-1, 2} {
			_, err := tx.db.Exec("UPDATE entries SET probe_success=?", invalid)
			requireFailure(t, err, "")
		}
		bad := c.Entry
		bad.Probe.Outcome = 99
		requireFailure(t, tx.Apply([]Change{{Entry: bad}}), "probe outcome")
		assertSession(t, tx, c)
		return nil
	}))
}

func TestSnapshotFormatsAndRestore(t *testing.T) {
	root := t.TempDir()
	s := storeFor(t, filepath.Join(root, "library"))
	items := []Change{fixedChange("1", "one"), fixedChange("2", "two"), fixedChange("3", "three")}
	for i, outcome := range []model.ProbeOutcome{model.ProbeUnknown, model.ProbeFailed, model.ProbePassed} {
		items[i].Entry.Probe = model.Probe{Time: time.Unix(1000, 0).UTC(), Status: "ok", Version: "v1", Outcome: outcome}
	}
	mustApply(t, s, items...)
	for _, format := range []SnapshotFormat{SnapshotLegacy, 0, 99} {
		path := filepath.Join(root, "refused.db")
		requireFailure(t, s.WithSnapshot(func(src SnapshotReader) error { return src.Snapshot(path, format) }), "")
		assertMissing(t, path)
	}
	for _, test := range []struct {
		name          string
		format, wrong SnapshotFormat
	}{{"probe", SnapshotProbe, SnapshotLegacy}, {"legacy", SnapshotLegacy, SnapshotProbe}} {
		t.Run(test.name, func(t *testing.T) {
			if test.format == SnapshotLegacy {
				for i := range items {
					items[i].Entry.Probe.Outcome = model.ProbeUnknown
					mustApply(t, s, Change{Entry: items[i].Entry})
				}
			}
			for _, inPlace := range []bool{false, true} {
				dest := storeFor(t, filepath.Join(t.TempDir(), "destination"))
				if inPlace {
					mustApply(t, dest, items[0])
					mustApply(t, dest, Change{Entry: items[0].Entry, Delete: true})
				}
				stage, err := dest.NewRestoreStage()
				requireOK(t, err)
				defer stage.Close()
				requireOK(t, s.WithSnapshot(func(src SnapshotReader) error { return src.Snapshot(stage.SnapshotPath(), test.format) }))
				assertMode(t, stage.SnapshotPath(), 0600)
				for _, wrong := range []SnapshotFormat{test.wrong, 0, 99} {
					_, err := stage.ReadEntries(wrong)
					requireFailure(t, err, "")
				}
				entries, err := stage.ReadEntries(test.format)
				requireOK(t, err)
				if len(entries) != len(items) {
					t.Fatal("wrong inventory")
				}
				for i, item := range items {
					if !reflect.DeepEqual(entries[i], item.Entry) {
						t.Fatal("snapshot lost probe history")
					}
					requireOK(t, createPrivateFile(stage.ConfigPath(item.Entry.ID), item.Data))
				}
				requireOK(t, stage.Seal(entries))
				requireOK(t, stage.Install())
				requireOK(t, dest.withSession(func(tx *session) error {
					assertSession(t, tx, items...)
					return checkSchema(tx.db)
				}))
			}
		})
	}
}

func TestSnapshotProbeIsNotActiveV2(t *testing.T) {
	root := t.TempDir()
	s := storeFor(t, filepath.Join(root, "library"))
	requireOK(t, makePrivateDir(s.Root))
	requireOK(t, makePrivateDir(filepath.Join(s.Root, configDir)))
	path := filepath.Join(s.Root, dbName)
	requireOK(t, snapshotEntries(path, nil, SnapshotProbe))
	s.MigrationBackup = func(SnapshotReader, RestoreStage, string) error {
		t.Fatal("migrated snapshot as active database")
		return nil
	}
	requireFailure(t, s.withSession(func(*session) error { t.Fatal("opened snapshot as active database"); return nil }), "schema")
	requireFailure(t, s.CheckRestoreTarget(), "schema")
	_, err := s.LookupEntries()
	requireFailure(t, err, "schema")
	requireOK(t, os.Remove(path))
	requireOK(t, createPrivateFile(path, nil))
	requireOK(t, writeSnapshot(path, nil, activeLayout(2)))
	_, err = ReadSnapshot(path, SnapshotProbe)
	requireFailure(t, err, "schema")
	requireOK(t, s.CheckRestoreTarget())
	assertMissing(t, filepath.Join(s.Root, "backups"))
}
