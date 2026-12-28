package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/rivo/tview"
)

func TestRefreshPreviewIdentifiesManagedTarget(t *testing.T) {
	for _, mode := range []string{"CLI", "CLI-name", "TUI"} {
		t.Run(mode, func(t *testing.T) {
			env := isolate(t)
			t.Setenv("NO_COLOR", "1")
			path := filepath.Join(env.home, "source.yaml")
			const name = "研发集群"
			const extra = `- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`
			put(t, path, config("https://before.invalid", "test-old")+extra)
			invoke(t, "y\n", "import", "--all-contexts", "--no-edit", "--name", name, path)
			before := entries(t, env.store)
			if len(before) != 2 {
				t.Fatal("需要两个同名条目")
			}
			target, other := before[0], before[1]
			if target.Context != "secondary" {
				target, other = other, target
			}
			put(t, path, config("https://after.invalid", "test-new")+extra)
			check := func(text string) {
				t.Helper()
				if strings.Contains(text, "test-new") || strings.Contains(text, "test-old") {
					t.Fatal("预览包含凭据")
				}
				if !strings.Contains(text, "refresh: "+name) || !strings.Contains(text, target.ID) || !strings.Contains(text, target.Context) ||
					strings.Contains(text, other.ID) || strings.Contains(text, "ignored-name") {
					t.Errorf("预览未标明受管名称、ID 和 context：\n%s", text)
				}
			}
			if mode == "TUI" {
				u := terminalUI{backend: testApp(env, locale.English).tuiBackend(), theme: tuiTheme{plain: true}}
				plan, problems, err := u.backend.Importer.PlanRefresh(t.Context(), target.ID)
				if err != nil || len(problems) != 0 {
					t.Fatalf("刷新计划失败：%v，问题数 %d", err, len(problems))
				}
				doc := importDocument(locale.English, importing.ImportSource{Kind: importing.LocalFile, Locator: path}, plan.Items(), problems)
				for _, width := range []int{56, 76, 82} {
					check(u.documentText(doc, width))
				}
				if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
					t.Fatalf("刷新提交：%d, %v", len(result.IDs), err)
				}
			} else {
				args := []string{"import", "--refresh", "--no-edit", "--context", target.Context, path}
				if mode == "CLI-name" {
					args = append(args, "--name", "ignored-name")
				}
				check(invoke(t, "y\n", args...))
			}
			after := entries(t, env.store)
			if len(after) != 2 {
				t.Fatal("刷新改变了条目数量")
			}
			for _, entry := range after {
				data, err := os.ReadFile(env.store.Path(entry.ID))
				if err != nil || storage.Digest(data) != entry.Digest || entry.Name != name {
					t.Fatalf("确认后条目 %s 的文件、摘要或名称不一致", entry.ID)
				}
				if entry.ID == target.ID {
					if entry.Context != target.Context || entry.Digest == target.Digest || !strings.Contains(string(data), "https://after.invalid") {
						t.Fatal("预览目标未按预期刷新")
					}
				} else if entry.ID != other.ID || entry.Context != other.Context || entry.Digest != other.Digest {
					t.Fatal("未选中的同名条目发生变化")
				}
			}
		})
	}
}

func TestTUIRefreshPreviewResponsive(t *testing.T) {
	path := "/配置/" + strings.Repeat("测试e\u0301", 20) + "/config.yaml"
	source := importing.ImportSource{Kind: importing.LocalFile, Locator: "/unused-request-path"}
	item := importing.ImportItem{
		Metadata: model.Metadata{Name: "研发 [red]"}, Context: "核心上下文", ExistingID: strings.Repeat("b", 32),
		Action: importing.ImportRefresh,
		Refresh: importing.RefreshDiff{
			Source:        model.Source{Kind: string(importing.LocalFile), Locator: path},
			After:         importing.RefreshConfig{Server: "https://新配置.invalid", Namespace: "default", NamespaceImplicit: true},
			AffectsShared: true, ClearsHistory: true, PathChanged: true,
		},
	}
	for _, tc := range []struct {
		lang locale.Language
		want []string
	}{
		{locale.English, []string{"refresh:", "API Server before: —", "Namespace before: —", "Namespace after: default (implicit)",
			"Global default: Does not reference this file", "Terminals that directly reference this file", "Existing shell and run copies stay unchanged.",
			"Refreshing clears the previous probe result.", "The API Server path will change."}},
		{locale.SimplifiedChinese, []string{"刷新：", "原 API 地址：—", "原命名空间：—", "新命名空间：default（隐式）",
			"全局默认：不引用此文件", "直接引用此文件的终端将使用更新后的配置。", "已有的 shell 和 run 配置副本不变。", "刷新会清除上次探测结果。", "API 地址的路径将改变。"}},
	} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", tc.lang, width), func(t *testing.T) {
				t.Setenv("NO_COLOR", "")
				u := terminalUI{backend: Backend{Lang: tc.lang}, theme: tuiTheme{plain: presentation.PlainColors()}}
				dialogContent := min(width, dialogWidth) - 4
				rendered := u.documentText(importDocument(tc.lang, source, []importing.ImportItem{item}, nil), dialogContent)
				for _, want := range append(append([]string{}, tc.want...), path, item.Context, item.ExistingID, "研发 [red[]", item.Refresh.After.Server) {
					if !strings.Contains(withoutWhitespace(rendered), withoutWhitespace(want)) {
						t.Errorf("缺少 %q：\n%s", want, rendered)
					}
				}
				if strings.Contains(rendered, source.Locator) || strings.ContainsAny(rendered, "\x1b…") {
					t.Error("显示了命令行路径，或预览值被截断")
				}
				for _, line := range strings.Split(rendered, "\n") {
					if tview.TaggedStringWidth(line) > dialogContent || strings.HasSuffix(line, " ") {
						t.Errorf("预览超出 %d 字格或含行尾空格：%q", dialogContent, line)
					}
				}
			})
		}
	}
}
