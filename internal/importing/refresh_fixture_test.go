package importing_test

import (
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

const refreshYAML = `apiVersion: v1
kind: Config
current-context: ctx
clusters:
- name: cluster
  cluster: {server: 'https://old.invalid?token=synthetic-secret'}
users:
- name: user
  user: {token: synthetic-secret}
contexts:
- name: ctx
  context: {cluster: cluster, user: user}
`

type refreshFixture struct {
	store         storage.Store
	runtime       activation.Runtime
	importer      importing.Importer
	target, other model.Entry
}

func newRefreshFixture(t *testing.T) refreshFixture {
	t.Helper()
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := activation.NewRuntime(home, store, "", "")
	f := refreshFixture{store: store, runtime: runtime, importer: importing.New(home, store, runtime)}
	f.target = model.Entry{
		ID: strings.Repeat("b", 32), Context: "ctx", Name: "custom", Group: "team", Tags: []string{"keep"}, Description: "managed",
		Source: model.Source{Kind: "file", Locator: filepath.Join(home, "source.yaml")},
		Digest: storage.Digest([]byte(refreshYAML)), Probe: model.Probe{Status: "available", Version: "v1"},
	}
	f.other = f.target
	f.other.ID = strings.Repeat("a", 32)
	f.other.Source.Locator = filepath.Join(home, "other.yaml")
	if err := os.WriteFile(f.target.Source.Locator, []byte(refreshYAML), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: f.target, Data: []byte(refreshYAML)}, {Entry: f.other, Data: []byte(refreshYAML)}})
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f refreshFixture) draft(t *testing.T) importing.ImportDraft {
	t.Helper()
	draft := importing.NewImportDraft()
	f.addSource(t, draft, f.target.Source.Locator)
	return draft
}

func (f refreshFixture) addSource(t *testing.T, draft importing.ImportDraft, path string) {
	t.Helper()
	sources, err := f.importer.ImportSources(importing.ImportSource{Kind: importing.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	if problems := draft.Add(t.Context(), opened, []string{"ctx"}, model.Metadata{Name: "suggestion"}); len(problems) != 0 {
		t.Fatal(problems)
	}
}

func (f refreshFixture) plans(t *testing.T) (importing.ImportPlan, importing.ImportPlan) {
	t.Helper()
	batch, _, err := f.importer.PlanImport(f.draft(t), true)
	if err != nil {
		t.Fatal(err)
	}
	selected, problems, err := f.importer.PlanRefresh(t.Context(), f.target.ID)
	if err != nil || len(problems) != 0 {
		t.Fatalf("refresh: %v, %v", problems, err)
	}
	if len(batch.Items()) != 1 || !reflect.DeepEqual(batch.Items(), selected.Items()) {
		t.Fatal("两个入口的预览不一致")
	}
	return batch, selected
}

// 对照目录记录和实际字节摘要，允许测试模拟外部修改后的不一致状态。
type refreshState struct {
	entries []model.Entry
	disk    map[string]string
	global  string
}

func (f refreshFixture) state(t *testing.T) refreshState {
	t.Helper()
	s := refreshState{global: f.runtime.DefaultID(), disk: map[string]string{}}
	if err := f.store.InTransaction(func(tx storage.Transaction) error {
		var err error
		s.entries, err = tx.List()
		if err != nil {
			return err
		}
		for _, e := range s.entries {
			data, err := tx.ReadCurrent(e)
			if err != nil {
				return err
			}
			s.disk[e.ID] = storage.Digest(data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func canonicalRefreshConfig(t *testing.T, host string) []byte {
	t.Helper()
	config, err := kube.Parse([]byte(strings.Replace(refreshYAML, "old.invalid", host, 1)))
	if err != nil {
		t.Fatal(err)
	}
	canonical, _, err := kube.Single(config, "ctx", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}
