package importconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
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
	importer := importconfig.New(home, store, activation.NewRuntime(home, store, "", ""))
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
	if result, err := concurrent.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatalf("concurrent import: %d, %v", len(result.IDs), err)
	}
	if result, err := stale.Commit(); len(result.IDs) != 0 || err == nil || !strings.Contains(err.Error(), "directory changed after preview") {
		t.Fatalf("stale import: %d, %v", len(result.IDs), err)
	}
	final, err := entries()
	if err != nil || len(final) != 1 || final[0].Context != "first" || final[0].Name != "confirmed" ||
		len(final[0].Tags) != 1 || final[0].Tags[0] != "keep" {
		t.Fatalf("stale preview changed the library: %+v, %v", final, err)
	}
	result, err := plan("first", "second").Commit()
	if err != nil || len(result.IDs) != 1 || result.IDs[0] == final[0].ID {
		t.Fatalf("重做计划应只返回新增的第二个 context: %v", err)
	}
	after, err := entries()
	if err != nil || len(after) != 2 {
		t.Fatalf("重新提交后条目数不正确: %v", err)
	}
	for _, entry := range after {
		if entry.Context == "second" && result.IDs[0] != entry.ID {
			t.Fatal("提交结果没有指向新增条目")
		}
	}
}

func TestRefreshAdoptsExternalEdit(t *testing.T) {
	home := t.TempDir()
	store, err := library.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	importer := importconfig.New(home, store, activation.NewRuntime(home, store, "", ""))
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

	var original catalog.Entry
	if err := store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		original = entries[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id := original.ID
	edited := []byte(strings.Replace(string(config), "namespace: default", "namespace: team-a", 1))
	if err := os.WriteFile(store.Path(id), edited, 0600); err != nil {
		t.Fatal(err)
	}

	refresh, problems, err := importer.PlanRefresh(t.Context(), id)
	if err != nil || len(problems) != 0 {
		t.Fatalf("refresh plan = %v, %v", problems, err)
	}
	if diff := refresh.Items()[0].Refresh; diff.Before.Namespace != "team-a" || diff.After.Namespace != "default" || diff.After.NamespaceImplicit {
		t.Fatal("刷新未使用磁盘当前命名空间与来源的显式 default")
	}
	if err := store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil || len(entries) != 1 || entries[0].Digest != original.Digest {
			t.Fatal("预览提前接管了外部修改")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := refresh.Commit(); err != nil {
		t.Fatalf("refresh commit: %v", err)
	}
	if err := store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].ID != id || !entries[0].SameMetadata(original) || entries[0].Source != original.Source || entries[0].Digest != original.Digest {
			t.Fatal("刷新改变了原目标或未恢复来源摘要")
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
