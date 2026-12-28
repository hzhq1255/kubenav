package terminal

import (
	"bytes"
	"fmt"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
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
				plan, problems, err := u.backend.importer.PlanRefresh(t.Context(), target.ID)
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

func TestCLIRefreshPreviewLocalNamespace(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	t.Setenv("NO_COLOR", "")
	source := filepath.Join(env.home, "配置 e\u0301.yaml")
	const server, token, query = "https://same.invalid:6443", "fixture-token", "fixture-query"
	put(t, source, strings.Replace(config(server+"?auth="+query, token), ", namespace: team", "", 1))
	invoke(t, "y\n", "import", "--no-edit", "--group", "team", "--tags", "blue", source)
	initial := entries(t, env.store)[0]
	invoke(t, "", "use", initial.ID)
	invoke(t, "", "ns", "local-only")
	before := entries(t, env.store)[0]
	before.Probe = model.Probe{Status: kube.Available, Version: "v1.35.0"}
	if err := env.store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: before}})
	}); err != nil {
		t.Fatal(err)
	}
	a := testApp(env, locale.English)
	copy, err := a.runtime.Open("session", activation.SwitchTarget{ID: before.ID}, "local-only")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.runtime.Close(copy); err != nil {
			t.Error(err)
		}
	})
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	managedPath := env.store.Path(before.ID)
	prior, copied := read(managedPath), read(copy.Path)
	args := []string{"import", "--refresh", "--no-edit", source}
	for _, answer := range []string{"\n", "y\n"} {
		var out, stderr bytes.Buffer
		wantCode := 2
		if answer == "y\n" {
			wantCode = 0
		}
		if code := Execute(args, strings.NewReader(answer), &out, &stderr); code != wantCode || out.Len() != 0 {
			t.Fatalf("刷新退出码 %d，预期 %d，stdout 字节数 %d", code, wantCode, out.Len())
		}
		text := stderr.String()
		for _, forbidden := range []string{"\x1b", token, query} {
			if strings.Contains(text, forbidden) {
				t.Fatal("非 TTY 预览包含样式或凭据")
			}
		}
		for _, want := range []string{"Refresh preview", before.ID, source, "API Server before: " + server,
			"API Server after: " + server, "Namespace before: local-only", "Namespace after: default (implicit)",
			"Global default: References this file", "Terminals that directly reference this file will use the updated configuration.",
			"Existing shell and run copies stay unchanged.", "Refreshing clears the previous probe result.", "[y/N]"} {
			if !strings.Contains(withoutWhitespace(text), withoutWhitespace(want)) {
				t.Errorf("刷新预览缺少 %q", want)
			}
		}
		after := entries(t, env.store)[0]
		data := read(managedPath)
		if after.ID != before.ID || !after.SameMetadata(before) || after.Source != before.Source ||
			a.environment.DefaultID() != before.ID || !bytes.Equal(copied, read(copy.Path)) {
			t.Fatal("条目身份、管理信息、默认引用或独立会话副本发生变化")
		}
		if wantCode == 2 {
			if after.Probe != before.Probe || after.Digest != before.Digest || !bytes.Equal(prior, data) {
				t.Fatal("空回车取消仍修改了文件、摘要或探测历史")
			}
		} else {
			details, err := kube.InspectManaged(data, after.Context)
			if err != nil || !details.NamespaceImplicit || after.Digest != initial.Digest || after.Probe != (model.Probe{}) {
				t.Fatal("确认后未恢复为来源的隐式命名空间，或未清除探测历史")
			}
		}
	}
}

func TestImportFocusWithHiddenAPIPath(t *testing.T) {
	env := isolate(t)
	path := filepath.Join(env.home, "focus.yaml")
	const origin = "https://same.invalid"
	put(t, path, config(origin+"/private", "test"))
	a := testApp(env, locale.English)
	source := importing.ImportSource{Kind: importing.LocalFile, Locator: env.home + "/./focus.yaml"}
	draft, problems, err := interaction.CollectImport(t.Context(), a.importer, source, model.Metadata{}, interaction.ImportSelection{All: true})
	if err != nil || len(problems) != 0 {
		t.Fatalf("导入来源读取失败: %v，问题数 %d", err, len(problems))
	}
	plan, _, err := a.importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if items := plan.Items(); len(items) != 1 || items[0].Server != origin {
		t.Fatal("预览应隐藏 API 路径")
	}
	result, err := plan.Commit()
	if err != nil || len(result.IDs) != 1 || result.IDs[0] != entries(t, env.store)[0].ID {
		t.Fatal("隐藏 API 路径后未能定位新增条目")
	}
}

func TestRefreshRequiresCompletePreview(t *testing.T) {
	env := isolate(t)
	path := filepath.Join(env.home, "refresh.yaml")
	const origin = "https://same.invalid"
	put(t, path, config(origin+"/sensitive-before", "test"))
	invoke(t, "y\n", "import", "--no-edit", path)
	before := entries(t, env.store)[0]
	put(t, path, config(origin+"/sensitive-after", "test"))
	args := []string{"import", "--refresh", "--no-edit", path}
	var out, diag bytes.Buffer
	if code := Execute(args, strings.NewReader("n\n"), &out, &diag); code != 2 ||
		strings.Contains(diag.String(), "sensitive-") || !strings.Contains(diag.String(), "The API Server path will change.") {
		t.Fatal("仅 API 路径变化时应提示变化而不显示原文")
	}
	for _, label := range []string{"API Server after", "Write the previewed changes?"} {
		w := &failPreviewAt{label: label}
		input := strings.NewReader("y\n")
		code := Execute(args, input, &out, w)
		data, err := os.ReadFile(env.store.Path(before.ID))
		if !w.failed || code != 1 || input.Len() != 2 || err != nil || storage.Digest(data) != before.Digest ||
			entries(t, env.store)[0].Digest != before.Digest {
			t.Fatalf("%s: failed=%v exit=%d unread=%d err=%v", label, w.failed, code, input.Len(), err)
		}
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
				u := terminalUI{backend: tuiBackend{lang: tc.lang}, theme: tuiTheme{plain: presentation.PlainColors()}}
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
