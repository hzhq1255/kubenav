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

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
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
	store         library.Store
	runtime       activation.Runtime
	importer      importconfig.Importer
	target, other catalog.Entry
}

func newRefreshFixture(t *testing.T) refreshFixture {
	t.Helper()
	home := t.TempDir()
	store, err := library.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := activation.NewRuntime(home, store, "", "")
	f := refreshFixture{store: store, runtime: runtime, importer: importconfig.New(home, store, runtime)}
	f.target = catalog.Entry{
		ID: strings.Repeat("b", 32), Context: "ctx", Name: "custom", Group: "team", Tags: []string{"keep"}, Description: "managed",
		Source: catalog.Source{Kind: "file", Locator: filepath.Join(home, "source.yaml")},
		Digest: library.Digest([]byte(refreshYAML)), Probe: catalog.Probe{Status: "available", Version: "v1"},
	}
	f.other = f.target
	f.other.ID = strings.Repeat("a", 32)
	f.other.Source.Locator = filepath.Join(home, "other.yaml")
	if err := os.WriteFile(f.target.Source.Locator, []byte(refreshYAML), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.InTransaction(func(tx library.Transaction) error {
		return tx.Apply([]library.Change{{Entry: f.target, Data: []byte(refreshYAML)}, {Entry: f.other, Data: []byte(refreshYAML)}})
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f refreshFixture) draft(t *testing.T) importconfig.ImportDraft {
	t.Helper()
	draft := importconfig.NewImportDraft()
	f.addSource(t, draft, f.target.Source.Locator)
	return draft
}

func (f refreshFixture) addSource(t *testing.T, draft importconfig.ImportDraft, path string) {
	t.Helper()
	sources, err := f.importer.ImportSources(importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: path})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	if problems := draft.Add(t.Context(), opened, []string{"ctx"}, catalog.Metadata{Name: "suggestion"}); len(problems) != 0 {
		t.Fatal(problems)
	}
}

func (f refreshFixture) plans(t *testing.T) (importconfig.ImportPlan, importconfig.ImportPlan) {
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
	entries []catalog.Entry
	disk    map[string]string
	global  string
}

func (f refreshFixture) state(t *testing.T) refreshState {
	t.Helper()
	s := refreshState{global: f.runtime.DefaultID(), disk: map[string]string{}}
	if err := f.store.InTransaction(func(tx library.Transaction) error {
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
			s.disk[e.ID] = library.Digest(data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

type failingImportStore struct {
	library.Store
	after error
}

func (s *failingImportStore) InTransaction(fn func(library.Transaction) error) error {
	if err := s.Store.InTransaction(fn); err != nil {
		return err
	}
	return s.after
}

func TestImportResultRequiresSuccessfulTransaction(t *testing.T) {
	f := newRefreshFixture(t)
	store := &failingImportStore{Store: f.store}
	f.importer = importconfig.New(filepath.Dir(f.store.Root), store, f.runtime)
	batch, _ := f.plans(t)
	// 即使 Apply 已返回成功，外层事务报错时也不能把计划中的 ID 当成成功结果。
	store.after = errors.New("transaction completion failed")
	result, err := batch.Commit()
	if !errors.Is(err, store.after) || len(result.IDs) != 0 {
		t.Fatalf("事务失败仍返回成功结果: %d, %v", len(result.IDs), err)
	}
}

func TestRefreshDiffLocalNamespace(t *testing.T) {
	f := newRefreshFixture(t)
	if _, err := f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.target.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runtime.Switch("", "local-only"); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	batch, selected := f.plans(t)
	item := selected.Items()[0]
	want := importconfig.RefreshDiff{
		Source: f.target.Source, GlobalDefault: true, AffectsShared: true, ClearsHistory: true,
		Before: importconfig.RefreshConfig{Server: "https://old.invalid", Namespace: "local-only"},
		After:  importconfig.RefreshConfig{Server: "https://old.invalid", Namespace: "default", NamespaceImplicit: true},
	}
	if item.Refresh != want || item.ExistingID != f.target.ID || !reflect.DeepEqual(item.Metadata, f.target.Metadata()) || strings.Contains(fmt.Sprint(item), "synthetic-secret") {
		t.Fatal("未按真实目标、受管命名空间及来源候选生成脱敏差异")
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("预览改变了库或默认入口")
	}
	if result, err := batch.Commit(); len(result.IDs) != 1 || err != nil {
		t.Fatalf("commit: %d, %v", len(result.IDs), err)
	}
	after := f.state(t)
	if len(after.entries) != 2 || after.global != f.target.ID || after.disk[f.other.ID] != f.other.Digest {
		t.Fatal("刷新改变了同名条目或全局默认")
	}
	for _, e := range after.entries {
		if e.ID == f.other.ID {
			if !reflect.DeepEqual(e, f.other) {
				t.Fatal("同名条目被修改")
			}
			continue
		}
		if e.ID != f.target.ID || !e.SameMetadata(f.target) || e.Source != f.target.Source || e.Probe != (catalog.Probe{}) || e.Digest != after.disk[e.ID] {
			t.Fatal("目标管理信息、历史或摘要不符")
		}
		data, err := os.ReadFile(f.store.Path(e.ID))
		if err != nil {
			t.Fatal(err)
		}
		d, err := kube.InspectManaged(data, e.Context)
		if err != nil || !d.NamespaceImplicit || d.Namespace != "default" {
			t.Fatal("未写入预览中的隐式 default")
		}
	}
}

func TestRefreshSelectedUsesPreviewedCandidate(t *testing.T) {
	f := newRefreshFixture(t)
	candidate := strings.Replace(refreshYAML, "old.invalid", "new.invalid", 1)
	if err := os.WriteFile(f.target.Source.Locator, []byte(candidate), 0600); err != nil {
		t.Fatal(err)
	}
	_, selected := f.plans(t)
	if err := os.Remove(f.target.Source.Locator); err != nil {
		t.Fatal(err)
	}
	if result, err := selected.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatalf("commit: %d, %v", len(result.IDs), err)
	}
	data, err := os.ReadFile(f.store.Path(f.target.ID))
	if err != nil {
		t.Fatal(err)
	}
	d, err := kube.InspectManaged(data, f.target.Context)
	if err != nil || d.Server != "https://new.invalid" || d.Server != selected.Items()[0].Refresh.After.Server {
		t.Fatal("按 ID 刷新没有发布预览时的候选")
	}
}

func TestRefreshPreviewHidesServerPaths(t *testing.T) {
	const origin = "https://api.invalid:8443"
	const oldPath = "/proxy/private-old%2Ftenant"
	const newPath = "/proxy/private-new%2Ftenant"
	const addedPath = "/proxy/private-added"
	f := newRefreshFixture(t)
	addedSource := filepath.Join(filepath.Dir(f.store.Root), "added.yaml")
	write := func(path, server string) {
		t.Helper()
		data := strings.Replace(refreshYAML, "https://old.invalid", server, 1)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(f.store.Path(f.target.ID), origin+oldPath)
	write(f.target.Source.Locator, origin+newPath)
	write(addedSource, origin+addedPath)
	_, selected := f.plans(t)
	draft := f.draft(t)
	f.addSource(t, draft, addedSource)
	batch, _, err := f.importer.PlanImport(draft, true)
	if err != nil {
		t.Fatal(err)
	}
	items := batch.Items()
	if len(items) != 2 || items[0].Action != catalog.ImportRefresh || items[1].Action != catalog.ImportAdd || items[1].ExistingServer || items[1].Reason != catalog.ImportNew {
		t.Fatal("同主机不同路径的候选被错误合并或判定为同一地址")
	}
	for _, item := range append(items, selected.Items()...) {
		if item.Server != origin || strings.Contains(fmt.Sprint(item), "private-") || strings.Contains(fmt.Sprint(item), "synthetic-secret") {
			t.Fatal("预览泄漏了路径或查询参数")
		}
		if item.Action == catalog.ImportRefresh && (item.Refresh.Before.Server != origin || item.Refresh.After.Server != origin || !item.Refresh.PathChanged) {
			t.Fatal("同主机换路径应仅显示协议、主机、端口和路径变更标记")
		}
	}
	result, err := batch.Commit()
	if err != nil || len(result.IDs) != 2 {
		t.Fatalf("混合批次提交失败: %d, %v", len(result.IDs), err)
	}
	if result.IDs[0] != f.target.ID {
		t.Fatal("刷新结果未保留预览目标 ID")
	}
	want := map[string]string{f.target.Source.Locator: origin + newPath, addedSource: origin + addedPath}
	for _, entry := range f.state(t).entries {
		server, ok := want[entry.Source.Locator]
		if !ok {
			continue
		}
		if entry.Source.Locator == addedSource && entry.ID != result.IDs[1] {
			t.Fatal("新增结果与实际落库 ID 不一致")
		}
		data, err := os.ReadFile(f.store.Path(entry.ID))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := kube.Parse(data)
		if err != nil || cfg.Clusters["cluster"] == nil || cfg.Clusters["cluster"].Server != server+"?token=synthetic-secret" {
			t.Fatal("写入时丢失了候选的完整 API 地址")
		}
		delete(want, entry.Source.Locator)
	}
	if len(want) != 0 {
		t.Fatal("未找到全部写入的来源")
	}
	write(f.target.Source.Locator, "https://other.invalid"+newPath)
	_, hostOnly := f.plans(t)
	if hostOnly.Items()[0].Refresh.PathChanged {
		t.Fatal("只换主机时不应报告路径变化")
	}
}

func TestRefreshDiffCandidateAndCancellation(t *testing.T) {
	f := newRefreshFixture(t)
	candidate := strings.Replace(refreshYAML, "old.invalid", "new.invalid", 1)
	candidate = strings.Replace(candidate, "user: user}", "user: user, namespace: default}", 1)
	if err := os.WriteFile(f.target.Source.Locator, []byte(candidate), 0600); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(refreshYAML, "old.invalid", "disk.invalid", 1)
	if err := os.WriteFile(f.store.Path(f.target.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	_, selected := f.plans(t)
	diff := selected.Items()[0].Refresh
	if diff.GlobalDefault || diff.Before != (importconfig.RefreshConfig{Server: "https://disk.invalid", Namespace: "default", NamespaceImplicit: true}) || diff.After != (importconfig.RefreshConfig{Server: "https://new.invalid", Namespace: "default"}) {
		t.Fatal("未区分磁盘、候选或显式 default")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := f.importer.PlanRefresh(ctx, f.target.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if err := os.Remove(f.target.Source.Locator); err != nil {
		t.Fatal(err)
	}
	failed, problems, err := f.importer.PlanRefresh(t.Context(), f.target.ID)
	if err != nil || len(problems) != 1 || failed.HasChanges() {
		t.Fatal("来源读取失败仍有可提交变更")
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("取消或失败后改写了受管文件、目录摘要或历史")
	}
}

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
				err = f.store.InTransaction(func(tx library.Transaction) error {
					return tx.Apply([]library.Change{{Entry: e, Delete: kind == "delete"}})
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			before := f.state(t)
			for _, plan := range []importconfig.ImportPlan{batch, selected} {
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

func TestRefreshDefaultDirectoryEntry(t *testing.T) {
	for _, kind := range []string{"symlink", "case-root", "case-file", "hardlink", "hardlink-same-name"} {
		t.Run(kind, func(t *testing.T) {
			f := newRefreshFixture(t)
			home := filepath.Dir(f.store.Root)
			path := f.store.Path(f.target.ID)
			global := filepath.Join(home, ".kube", "config")
			if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
				t.Fatal(err)
			}
			alias := path
			want := true
			switch kind {
			case "symlink":
				alias = filepath.Join(home, "link")
				if err := os.Symlink(path, alias); err != nil {
					t.Fatal(err)
				}
			case "case-root", "case-file":
				if kind == "case-root" {
					alias = filepath.Join(home, "LIBRARY", "configs", filepath.Base(path))
				} else {
					alias = filepath.Join(filepath.Dir(path), strings.ToUpper(filepath.Base(path)))
				}
				if _, err := os.Stat(alias); errors.Is(err, os.ErrNotExist) {
					// 区分大小写的卷上，大小写不同的目录项即使硬链接到同一文件，也不随刷新替换。
					want = false
					if err := os.MkdirAll(filepath.Dir(alias), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.Link(path, alias); err != nil {
						t.Fatal(err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				t.Logf("大小写别名引用同一目录项: %t", want)
			case "hardlink", "hardlink-same-name":
				want = false
				alias = filepath.Join(filepath.Dir(path), "unrelated.yaml")
				if kind == "hardlink-same-name" {
					alias = filepath.Join(home, filepath.Base(path))
				}
				if err := os.Link(path, alias); err != nil {
					t.Fatal(err)
				}
			}
			batch, selected := f.plans(t)
			if err := os.Symlink(alias, global); err != nil {
				t.Fatal(err)
			}
			_, current := f.plans(t)
			if current.Items()[0].Refresh.GlobalDefault != want {
				t.Fatalf("预览全局默认影响应为 %t", want)
			}
			before := f.state(t)
			if want {
				for _, plan := range []importconfig.ImportPlan{batch, selected} {
					if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil {
						t.Fatalf("切换默认入口后仍提交: %d, %v", len(result.IDs), err)
					}
				}
				if !reflect.DeepEqual(before, f.state(t)) {
					t.Fatal("过期计划写入了配置库")
				}
			} else if result, err := batch.Commit(); len(result.IDs) != 1 || err != nil {
				t.Fatalf("无关硬链接阻止了刷新: %d, %v", len(result.IDs), err)
			}
		})
	}
}

func TestRefreshDanglingDefault(t *testing.T) {
	f := newRefreshFixture(t)
	global := filepath.Join(filepath.Dir(f.store.Root), ".kube", "config")
	if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
		t.Fatal(err)
	}
	const missing = "../missing-external.yaml"
	if err := os.Symlink(missing, global); err != nil {
		t.Fatal(err)
	}
	batch, _ := f.plans(t)
	if batch.Items()[0].Refresh.GlobalDefault {
		t.Fatal("悬空软链不应引用刷新目标")
	}
	if result, err := batch.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatalf("悬空默认入口阻止了正常刷新: %d, %v", len(result.IDs), err)
	}
	if dest, err := os.Readlink(global); err != nil || dest != missing {
		t.Fatalf("刷新改动了悬空默认入口: %v", err)
	}
	batch, selected := f.plans(t)
	if _, err := f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.target.ID}); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	for _, plan := range []importconfig.ImportPlan{batch, selected} {
		if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil || !strings.Contains(err.Error(), "directory changed after preview") {
			t.Fatalf("悬空默认入口切换到目标后未拒绝旧计划: %d, %v", len(result.IDs), err)
		}
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("拒绝旧计划后库或默认入口发生变化")
	}
}

func TestRefreshDefaultResolutionFailure(t *testing.T) {
	f := newRefreshFixture(t)
	batch, selected := f.plans(t)
	global := filepath.Join(filepath.Dir(f.store.Root), ".kube", "config")
	if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("config", global); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	if _, _, err := f.importer.PlanImport(f.draft(t), true); err == nil {
		t.Fatal("批量刷新忽略默认入口软链循环")
	}
	if _, _, err := f.importer.PlanRefresh(t.Context(), f.target.ID); err == nil {
		t.Fatal("按 ID 刷新忽略默认入口软链循环")
	}
	for _, plan := range []importconfig.ImportPlan{batch, selected} {
		if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil {
			t.Fatalf("默认入口解析失败仍提交: %d, %v", len(result.IDs), err)
		}
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("默认入口解析失败后库或文件发生变化")
	}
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

func TestImportDuplicateAfterExternalEdit(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		t.Run(fmt.Sprintf("refresh=%t", refresh), func(t *testing.T) {
			f := newRefreshFixture(t)
			// 使用待导入来源本身的规范化结果，排除 YAML 格式差异。
			data := []byte(strings.Replace(refreshYAML, "old.invalid", "another.invalid", 1))
			canonical := canonicalRefreshConfig(t, "another.invalid")
			path := filepath.Join(filepath.Dir(f.store.Root), "third.yaml")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			draft := importconfig.NewImportDraft()
			f.addSource(t, draft, path)
			if refresh {
				f.addSource(t, draft, f.target.Source.Locator)
			}
			stale, _, err := f.importer.PlanImport(draft, refresh)
			if err != nil || stale.Items()[0].Action != catalog.ImportAdd {
				t.Fatalf("初始预览未新增: %v", err)
			}
			if err := os.WriteFile(f.store.Path(f.other.ID), canonical, 0600); err != nil {
				t.Fatal(err)
			}
			before := f.state(t)
			plan, _, err := f.importer.PlanImport(draft, refresh)
			if err != nil {
				t.Fatal(err)
			}
			item := plan.Items()[0]
			if item.Action != catalog.ImportSkip || item.Reason != catalog.ImportIdentical || item.ExistingID != f.other.ID {
				t.Error("未按另一来源的实际受管摘要跳过重复配置")
			}
			if result, err := stale.Commit(); len(result.IDs) != 0 || err == nil {
				t.Fatalf("未拒绝过期新增: %d, %v", len(result.IDs), err)
			}
			if !reflect.DeepEqual(before, f.state(t)) {
				t.Fatal("预览或过期提交改变了库")
			}
			want := 0
			if refresh {
				want = 1
			}
			if result, err := plan.Commit(); len(result.IDs) != want || err != nil {
				t.Fatalf("确认时重复导入或遗漏同来源刷新: %d, %v", len(result.IDs), err)
			}
			after := f.state(t)
			if len(after.entries) != 2 || after.disk[f.other.ID] != library.Digest(canonical) {
				t.Fatal("重复新增或改写了另一来源")
			}
			for _, e := range after.entries {
				if e.ID == f.other.ID && !reflect.DeepEqual(e, f.other) {
					t.Fatal("不应接管另一来源的目录摘要或清除历史")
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
				wantAction, wantID, count := catalog.ImportAdd, "", 2
				switch kind {
				case "retained-elsewhere":
					files[f.store.Path(f.other.ID)] = b
					wantAction, wantID, count = catalog.ImportSkip, f.other.ID, 1
				case "same-as-candidate":
					files[path] = c
					wantAction, wantID, count = catalog.ImportSkip, f.target.ID, 1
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
				draft := importconfig.NewImportDraft()
				for _, source := range paths {
					f.addSource(t, draft, source)
				}
				plan, _, err := f.importer.PlanImport(draft, true)
				if err != nil {
					t.Fatal(err)
				}
				items := plan.Items()
				old, added := items[refreshIndex], items[1-refreshIndex]
				if old.Action != catalog.ImportRefresh || old.ExistingID != f.target.ID || added.Action != wantAction || added.ExistingID != wantID {
					t.Fatalf("刷新或去重目标错误，新增来源动作=%v ID=%q", added.Action, added.ExistingID)
				}
				if !reflect.DeepEqual(before, f.state(t)) {
					t.Fatal("预览写入了受管库")
				}
				if result, err := plan.Commit(); len(result.IDs) != count || err != nil {
					t.Fatalf("批量提交: %d, %v", len(result.IDs), err)
				}
				after := f.state(t)
				if len(after.entries) != 1+count || after.disk[f.target.ID] != library.Digest(c) || after.disk[f.other.ID] != before.disk[f.other.ID] {
					t.Fatal("刷新未按原 ID 替换或改变了独立条目")
				}
				for _, e := range after.entries {
					if e.ID != f.target.ID && e.ID != f.other.ID && (e.Source.Locator != path || e.Digest != library.Digest(b) || after.disk[e.ID] != e.Digest) {
						t.Fatal("新来源未保留被替换前的配置")
					}
				}
			})
		}
	}
}
