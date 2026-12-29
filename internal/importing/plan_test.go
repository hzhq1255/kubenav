package importing_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type failingImportStore struct {
	storage.Store
	after error
}

func (s *failingImportStore) InTransaction(fn func(storage.Transaction) error) error {
	if err := s.Store.InTransaction(fn); err != nil {
		return err
	}
	return s.after
}

func TestImportResultRequiresSuccessfulTransaction(t *testing.T) {
	f := newRefreshFixture(t)
	store := &failingImportStore{Store: f.store}
	f.importer = importing.New(filepath.Dir(f.store.Root), store, f.runtime)
	batch, _ := f.plans(t)
	// 即使 Apply 已返回成功，外层事务报错时也不能发布成功结果。
	store.after = errors.New("transaction completion failed")
	result, err := batch.Commit()
	if !errors.Is(err, store.after) || len(result.IDs) != 0 {
		t.Fatalf("事务失败仍返回成功结果: %d, %v", len(result.IDs), err)
	}
}

func TestImportPlanRejectsAStalePreviewWithoutWriting(t *testing.T) {
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	importer := importing.New(home, store, activation.NewRuntime(home, store, "", ""))
	entries := func() ([]model.Entry, error) {
		var entries []model.Entry
		err := store.InTransaction(func(tx storage.Transaction) error {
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
	sources, err := importer.ImportSources(importing.ImportSource{Kind: importing.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	source, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan := func(contexts ...string) importing.ImportPlan {
		t.Helper()
		draft := importing.NewImportDraft()
		if problems := draft.Add(t.Context(), source, contexts, model.Metadata{}); len(problems) != 0 {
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
	if len(items) != 2 || items[0].Action != importing.ImportAdd || items[1].Metadata.Name != "demo/second" {
		t.Fatalf("unexpected preview: %+v", items)
	}
	if entries, err := entries(); err != nil || len(entries) != 0 {
		t.Fatalf("preview wrote entries: %v, %v", entries, err)
	}

	concurrent := plan("first")
	if err := concurrent.EditNew(0, model.Metadata{Name: "confirmed", Tags: []string{"keep"}}); err != nil {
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
	found := false
	for _, entry := range after {
		if entry.Context == "second" {
			if result.IDs[0] != entry.ID {
				t.Fatal("提交结果没有指向新增条目")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("重新提交后缺少 second 对应的条目")
	}
}
