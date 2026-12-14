package importconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
)

func TestImportPlanRejectsAStalePreviewWithoutWriting(t *testing.T) {
	home := t.TempDir()
	store, err := library.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	importer := importconfig.New(home, store)
	entries := func() ([]catalog.Entry, error) {
		var entries []catalog.Entry
		err := store.InTransaction(func(tx library.Transaction) error {
			var err error
			entries, err = tx.List()
			return err
		})
		return entries, err
	}
	config := []byte(`apiVersion: v1
kind: Config
current-context: first
clusters:
- name: cluster
  cluster:
    server: https://demo.example.invalid
contexts:
- name: first
  context: {cluster: cluster}
- name: second
  context: {cluster: cluster, namespace: another}
`)
	path := filepath.Join(home, "demo.yaml")
	if err := os.WriteFile(path, config, 0600); err != nil {
		t.Fatal(err)
	}
	sources, err := importer.ImportSources(importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	source, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan := func(contexts ...string) importconfig.ImportPlan {
		t.Helper()
		draft := importconfig.NewImportDraft()
		if problems := draft.Add(t.Context(), source, contexts, catalog.Metadata{}); len(problems) != 0 {
			t.Fatalf("could not prepare contexts: %v", problems)
		}
		p, _, err := importer.PlanImport(draft, false)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	stale := plan("first", "first", "second")
	items := stale.Items()
	if len(items) != 2 || items[0].Action != catalog.ImportAdd || items[1].Metadata.Name != "demo/second" {
		t.Fatalf("unexpected preview: %+v", items)
	}
	if entries, err := entries(); err != nil || len(entries) != 0 {
		t.Fatalf("preview wrote entries: %v, %v", entries, err)
	}

	concurrent := plan("first")
	if err := concurrent.EditNew(0, catalog.Metadata{Name: "confirmed", Tags: []string{"keep"}}); err != nil {
		t.Fatal(err)
	}
	view := concurrent.Items()
	view[0].Metadata.Tags[0] = "mutated outside the plan"
	if count, err := concurrent.Commit(); err != nil || count != 1 {
		t.Fatalf("concurrent import: %d, %v", count, err)
	}
	if count, err := stale.Commit(); count != 0 || err == nil || !strings.Contains(err.Error(), "directory changed after preview") {
		t.Fatalf("stale import: %d, %v", count, err)
	}
	final, err := entries()
	if err != nil || len(final) != 1 || final[0].Context != "first" || final[0].Name != "confirmed" ||
		len(final[0].Tags) != 1 || final[0].Tags[0] != "keep" {
		t.Fatalf("stale preview changed the library: %+v, %v", final, err)
	}
}

func TestRefreshAdoptsExternalEdit(t *testing.T) {
	home := t.TempDir()
	store, err := library.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	importer := importconfig.New(home, store)
	config := []byte(`apiVersion: v1
kind: Config
current-context: ctx-a
clusters:
- name: cluster
  cluster: {server: https://demo.example.invalid}
users:
- name: user
  user: {token: t}
contexts:
- name: ctx-a
  context: {cluster: cluster, user: user, namespace: default}
`)
	path := filepath.Join(home, "demo.yaml")
	if err := os.WriteFile(path, config, 0600); err != nil {
		t.Fatal(err)
	}
	sources, err := importer.ImportSources(importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	source, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	draft := importconfig.NewImportDraft()
	if problems := draft.Add(t.Context(), source, []string{"ctx-a"}, catalog.Metadata{Name: "alpha"}); len(problems) != 0 {
		t.Fatalf("draft: %v", problems)
	}
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Commit(); err != nil {
		t.Fatal(err)
	}

	var id string
	if err := store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		id = entries[0].ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	edited := []byte(strings.Replace(string(config), "namespace: default", "namespace: team-a", 1))
	if err := os.WriteFile(store.Path(id), edited, 0600); err != nil {
		t.Fatal(err)
	}

	refresh, problems, err := importer.PlanRefresh(t.Context(), id)
	if err != nil || len(problems) != 0 {
		t.Fatalf("refresh plan = %v, %v", problems, err)
	}
	if _, err := refresh.Commit(); err != nil {
		t.Fatalf("refresh commit: %v", err)
	}
	if err := store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		data, err := tx.Read(entries[0])
		if err != nil {
			return err
		}
		_, details, err := kube.ParseManaged(data, entries[0].Context)
		if err != nil || details.Namespace != "default" {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("刷新未恢复来源 namespace: %v", err)
	}
}
