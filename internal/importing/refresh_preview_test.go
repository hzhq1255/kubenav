package importing_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
)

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
	want := importing.RefreshDiff{
		Source: f.target.Source, GlobalDefault: true, AffectsShared: true, ClearsHistory: true,
		Before: importing.RefreshConfig{Server: "https://old.invalid", Namespace: "local-only"},
		After:  importing.RefreshConfig{Server: "https://old.invalid", Namespace: "default", NamespaceImplicit: true},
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
		if e.ID != f.target.ID || !e.SameMetadata(f.target) || e.Source != f.target.Source || e.Probe != (model.Probe{}) || e.Digest != after.disk[e.ID] {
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
	if len(items) != 2 || items[0].Action != importing.ImportRefresh || items[1].Action != importing.ImportAdd || items[1].ExistingServer || items[1].Reason != importing.ImportNew {
		t.Fatal("同主机不同路径的候选被错误合并或判定为同一地址")
	}
	for _, item := range append(items, selected.Items()...) {
		if item.Server != origin || strings.Contains(fmt.Sprint(item), "private-") || strings.Contains(fmt.Sprint(item), "synthetic-secret") {
			t.Fatal("预览泄漏了路径或查询参数")
		}
		if item.Action == importing.ImportRefresh && (item.Refresh.Before.Server != origin || item.Refresh.After.Server != origin || !item.Refresh.PathChanged) {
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
		if entry.Source.Locator == addedSource && entry.ID != result.IDs[1] {
			t.Fatal("新增结果与实际落库 ID 不一致")
		}
		server, ok := want[entry.Source.Locator]
		if !ok {
			continue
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
	if diff.GlobalDefault || diff.Before != (importing.RefreshConfig{Server: "https://disk.invalid", Namespace: "default", NamespaceImplicit: true}) || diff.After != (importing.RefreshConfig{Server: "https://new.invalid", Namespace: "default"}) {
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
	plan, issues, err := f.importer.PlanRefresh(ctx, f.target.ID)
	if plan != nil || issues != nil || errs.Primary(err) != context.Canceled || !errors.Is(err, problems[0].Err) {
		t.Fatal("取消刷新未保留打开失败原因，或返回了可提交的计划")
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("取消或失败后改写了受管文件、目录摘要或历史")
	}
}
