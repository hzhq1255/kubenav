package importing_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestRefreshRejectsInvalidExternalEdit(t *testing.T) {
	f := newRefreshFixture(t)
	if err := os.WriteFile(f.store.Path(f.target.ID), []byte("invalid: [synthetic-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	if _, _, err := f.importer.PlanImport(f.draft(t), true); err == nil || strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatal("批量刷新未安全拒绝损坏文件")
	}
	if _, _, err := f.importer.PlanRefresh(t.Context(), f.target.ID); err == nil || strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatal("按 ID 刷新未安全拒绝损坏文件")
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("刷新改变了损坏原件或目录记录")
	}
}

func TestRefreshRejectsChangedTarget(t *testing.T) {
	for _, kind := range []string{"delete", "default-on", "default-off", "disk", "ns", "rename"} {
		t.Run(kind, func(t *testing.T) {
			f := newRefreshFixture(t)
			if kind == "disk" {
				if err := os.WriteFile(f.store.Path(f.target.ID), []byte(refreshYAML+"# first edit\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "default-off" || kind == "ns" {
				if _, err := f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.target.ID}); err != nil {
					t.Fatal(err)
				}
			}
			batch, selected := f.plans(t)
			var err error
			switch kind {
			case "default-on":
				_, err = f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.target.ID})
			case "default-off":
				_, err = f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.other.ID})
			case "ns":
				_, err = f.runtime.Switch("", "changed")
			case "disk":
				err = os.WriteFile(f.store.Path(f.target.ID), []byte(refreshYAML+"# changed\n"), 0600)
			case "delete", "rename":
				e := f.target
				e.Name = "renamed"
				err = f.store.InTransaction(func(tx storage.Transaction) error {
					return tx.Apply([]storage.Change{{Entry: e, Delete: kind == "delete"}})
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			before := f.state(t)
			for _, plan := range []importing.ImportPlan{batch, selected} {
				if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil || !strings.Contains(err.Error(), "directory changed after preview") {
					t.Fatalf("stale commit: %d, %v", len(result.IDs), err)
				}
				if !reflect.DeepEqual(before, f.state(t)) {
					t.Fatal("拒绝后库或全局默认变化")
				}
			}
		})
	}
}

func TestRefreshBatchRetainedDigests(t *testing.T) {
	for _, kind := range []string{"replaced", "retained-elsewhere", "same-as-candidate"} {
		for _, first := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/refresh-first=%t", kind, first), func(t *testing.T) {
				f := newRefreshFixture(t)
				b := canonicalRefreshConfig(t, "external.invalid")
				c := canonicalRefreshConfig(t, "replacement.invalid")
				path := filepath.Join(filepath.Dir(f.store.Root), "new.yaml")
				files := map[string][]byte{f.store.Path(f.target.ID): b, f.target.Source.Locator: c, path: b}
				wantAction, wantID, count := importing.ImportAdd, "", 2
				switch kind {
				case "retained-elsewhere":
					files[f.store.Path(f.other.ID)] = b
					wantAction, wantID, count = importing.ImportSkip, f.other.ID, 1
				case "same-as-candidate":
					files[path] = c
					wantAction, wantID, count = importing.ImportSkip, f.target.ID, 1
				}
				for name, data := range files {
					if err := os.WriteFile(name, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				before := f.state(t)
				paths := []string{f.target.Source.Locator, path}
				refreshIndex := 0
				if !first {
					paths[0], paths[1] = paths[1], paths[0]
					refreshIndex = 1
				}
				draft := importing.NewImportDraft()
				for _, source := range paths {
					f.addSource(t, draft, source)
				}
				plan, _, err := f.importer.PlanImport(draft, true)
				if err != nil {
					t.Fatal(err)
				}
				items := plan.Items()
				old, added := items[refreshIndex], items[1-refreshIndex]
				if old.Action != importing.ImportRefresh || old.ExistingID != f.target.ID || added.Action != wantAction || added.ExistingID != wantID {
					t.Fatalf("刷新或去重目标错误，新增来源动作=%v ID=%q", added.Action, added.ExistingID)
				}
				if !reflect.DeepEqual(before, f.state(t)) {
					t.Fatal("预览写入了受管库")
				}
				if result, err := plan.Commit(); len(result.IDs) != count || err != nil {
					t.Fatalf("批量提交: %d, %v", len(result.IDs), err)
				}
				after := f.state(t)
				if len(after.entries) != 1+count || after.disk[f.target.ID] != storage.Digest(c) || after.disk[f.other.ID] != before.disk[f.other.ID] {
					t.Fatal("刷新未按原 ID 替换或改变了独立条目")
				}
				for _, e := range after.entries {
					if e.ID != f.target.ID && e.ID != f.other.ID && (e.Source.Locator != path || e.Digest != storage.Digest(b) || after.disk[e.ID] != e.Digest) {
						t.Fatal("新来源未保留被替换前的配置")
					}
				}
			})
		}
	}
}

func TestRefreshAdoptsExternalEdit(t *testing.T) {
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	importer := importing.New(home, store, activation.NewRuntime(home, store, "", ""))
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
	sources, err := importer.ImportSources(importing.ImportSource{Kind: importing.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	source, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	draft := importing.NewImportDraft()
	if problems := draft.Add(t.Context(), source, []string{"ctx-a"}, model.Metadata{Name: "alpha"}); len(problems) != 0 {
		t.Fatalf("draft: %v", problems)
	}
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Commit(); err != nil {
		t.Fatal(err)
	}

	var original model.Entry
	if err := store.InTransaction(func(tx storage.Transaction) error {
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
	if err := store.InTransaction(func(tx storage.Transaction) error {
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
	if err := store.InTransaction(func(tx storage.Transaction) error {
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
