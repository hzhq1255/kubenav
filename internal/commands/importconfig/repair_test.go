package importconfig_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const repairOriginal = `apiVersion: v1
kind: Config
current-context: east
clusters:
- name: c
  cluster: {server: https://old.invalid}
contexts:
- name: east
  context: {cluster: c}
`

const repairSource = `apiVersion: v1
kind: Config
current-context: west
clusters:
- name: c
  cluster:
    server: https://new.invalid/api?key=secret-query#secret-fragment
    certificate-authority: ca
users:
- name: u
  user:
    tokenFile: token
    exec:
      command: ./plugin
      apiVersion: client.authentication.k8s.io/v1beta1
contexts:
- name: west
  context: {cluster: c, namespace: wrong}
- name: east
  context: {cluster: c, user: u, namespace: team}
`

type repairFixture struct {
	home, path, file string
	entry            model.Entry
	store            storage.Store
	repairer         importconfig.Repairer
}

func writeRepairFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func newRepairFixture(t *testing.T, disk string) repairFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("KUBECONFIG", "")
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Digest: storage.Digest([]byte(repairOriginal)), Context: "east",
		Name: "office", Group: "ops", Tags: []string{"keep"}, Description: "original",
		Source: model.Source{Kind: "ssh", Locator: "unused.invalid", Path: "old"},
		Probe:  model.Probe{Time: time.Unix(100, 0).UTC(), Status: "ok", Version: "v1"},
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(repairOriginal)}})
	}); err != nil {
		t.Fatal(err)
	}
	path := store.Path(entry.ID)
	writeRepairFile(t, path, disk)
	if err := os.Mkdir(filepath.Join(home, ".kube"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(home, ".kube", "config")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, "candidate")
	writeRepairFile(t, file, repairSource)
	writeRepairFile(t, filepath.Join(home, "token"), "secret-token\n")
	writeRepairFile(t, filepath.Join(home, "ca"), "secret-ca")
	if err := os.WriteFile(filepath.Join(home, "plugin"), []byte("#!/bin/sh\ntouch \"$HOME/executed\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return repairFixture{home, path, file, entry, store, importconfig.NewRepairer(home, store)}
}

func (f repairFixture) checkState(t *testing.T, entry model.Entry, disk string) {
	t.Helper()
	if err := f.store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if len(entries) != 1 || !reflect.DeepEqual(entries[0], entry) {
			return errors.New("unexpected catalog identity, digest, metadata or probe history")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(f.path); err != nil || string(got) != disk {
		t.Fatal("unexpected managed file contents")
	}
	if link, err := os.Readlink(filepath.Join(f.home, ".kube", "config")); err != nil || link != f.path {
		t.Fatal("global default changed")
	}
	if _, err := os.Stat(filepath.Join(f.home, "executed")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("authentication plugin ran")
	}
}

func TestRepairPreviewAndCommit(t *testing.T) {
	for _, tc := range []struct {
		name, disk string
		fault      importconfig.RepairFault
	}{
		{"yaml", "secret-original: [", importconfig.RepairInvalidConfig},
		{"context", strings.ReplaceAll(repairOriginal, "east", "west"), importconfig.RepairContextMismatch},
		{"cluster", strings.Replace(repairOriginal, "cluster: c", "cluster: missing", 1), importconfig.RepairInvalidReferences},
		{"user", strings.Replace(repairOriginal, "cluster: c", "cluster: c, user: missing", 1), importconfig.RepairInvalidReferences},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRepairFixture(t, tc.disk)
			plan, err := f.repairer.PlanRepair(t.Context(), f.entry.ID, "~/candidate")
			if err != nil {
				t.Fatal(err)
			}
			v := plan.Preview()
			if v.ID != f.entry.ID || v.Name != f.entry.Name || v.Context != "east" || v.Fault != tc.fault ||
				v.Server != "https://new.invalid" || v.Namespace != "team" || !v.ClearsProbe || !v.AffectsShared ||
				v.BackupPath == "" || strings.Contains(fmt.Sprint(v), "secret-") {
				t.Fatal("incorrect or unsafe repair preview")
			}
			if _, err := os.Stat(v.BackupPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("preview created a rescue copy")
			}
			f.checkState(t, f.entry, tc.disk)
			writeRepairFile(t, f.file, "invalid: [")
			writeRepairFile(t, filepath.Join(f.home, "token"), "changed")
			if err := plan.Commit(); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(v.BackupPath); err != nil || string(b) != tc.disk {
				t.Fatal("rescue copy differs from original")
			}
			data, err := os.ReadFile(f.path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, details, err := kube.ParseManaged(data, "east")
			if err != nil || details.Namespace != v.Namespace || details.Server != "https://new.invalid/api" || details.User != "u" ||
				cfg.AuthInfos["u"].Token != "secret-token" || cfg.AuthInfos["u"].TokenFile != "" ||
				string(cfg.Clusters["c"].CertificateAuthorityData) != "secret-ca" || cfg.Clusters["c"].CertificateAuthority != "" {
				t.Fatal("commit did not publish the approved standalone candidate")
			}
			want := f.entry
			want.Probe = model.Probe{}
			want.Digest = storage.Digest(data)
			f.checkState(t, want, string(data))
		})
	}
}

func TestRepairRejectsCandidate(t *testing.T) {
	const disk = "broken: ["
	f := newRepairFixture(t, disk)
	for name, source := range map[string]string{
		"invalid":   "secret-token: [",
		"case":      strings.Replace(repairSource, "east", "East", 1),
		"duplicate": repairSource + "- name: east\n  context: {cluster: c}\n",
		"reference": strings.Replace(repairSource, "tokenFile: token", "tokenFile: missing-secret-token", 1),
		"userinfo":  strings.Replace(repairSource, "new.invalid", "secret-token@new.invalid", 1),
	} {
		t.Run(name, func(t *testing.T) {
			writeRepairFile(t, f.file, source)
			plan, err := f.repairer.PlanRepair(t.Context(), f.entry.ID, f.file)
			if err == nil || plan != nil || strings.Contains(err.Error(), "secret-") {
				t.Fatal("expected sanitized rejection")
			}
			f.checkState(t, f.entry, disk)
		})
	}
}

func TestRepairCancelAndStalePreview(t *testing.T) {
	const disk = "broken: ["
	f := newRepairFixture(t, disk)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if plan, err := f.repairer.PlanRepair(ctx, f.entry.ID, f.file); !errors.Is(err, context.Canceled) || plan != nil {
		t.Fatal("canceled preparation returned a plan")
	}
	for _, id := range []string{f.entry.Name, f.entry.ID[:8], strings.Repeat("b", 32)} {
		if plan, err := f.repairer.PlanRepair(t.Context(), id, f.file); err == nil || plan != nil {
			t.Fatal("accepted a name, partial or unknown ID")
		}
	}
	plan, err := f.repairer.PlanRepair(t.Context(), f.entry.ID, f.file)
	if err != nil {
		t.Fatal(err)
	}
	f.checkState(t, f.entry, disk)
	writeRepairFile(t, f.path, "changed: [")
	if err := plan.Commit(); err == nil {
		t.Fatal("overwrote a concurrent edit")
	}
	f.checkState(t, f.entry, "changed: [")
	if _, err := os.Stat(plan.Preview().BackupPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale plan created a rescue copy")
	}
}

func TestRepairBackupConflict(t *testing.T) {
	const disk = "broken: ["
	f := newRepairFixture(t, disk)
	plan, err := f.repairer.PlanRepair(t.Context(), f.entry.ID, f.file)
	if err != nil {
		t.Fatal(err)
	}
	backup := plan.Preview().BackupPath
	if err := os.MkdirAll(filepath.Dir(backup), 0700); err != nil {
		t.Fatal(err)
	}
	writeRepairFile(t, backup, "occupied")
	if err := plan.Commit(); err == nil {
		t.Fatal("published without preserving the original")
	}
	if b, err := os.ReadFile(backup); err != nil || string(b) != "occupied" {
		t.Fatal("existing rescue copy was overwritten")
	}
	f.checkState(t, f.entry, disk)
}

func TestRepairLeavesValidEditsForReconcile(t *testing.T) {
	for _, disk := range []string{repairOriginal, strings.Replace(repairOriginal, "old.invalid", "edited.invalid", 1)} {
		f := newRepairFixture(t, disk)
		if plan, err := f.repairer.PlanRepair(t.Context(), f.entry.ID, f.file); !errors.Is(err, importconfig.ErrRepairNotNeeded) || plan != nil {
			t.Fatal("valid file was not refused")
		}
		f.checkState(t, f.entry, disk)
		if err := f.store.InTransaction(func(tx storage.Transaction) error {
			_, _, adopted, err := environment.Reconcile(tx, f.entry)
			if err == nil && adopted != (disk != repairOriginal) {
				return errors.New("unexpected adoption result")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		want := f.entry
		want.Digest = storage.Digest([]byte(disk))
		f.checkState(t, want, disk)
	}
}
