package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/library"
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
				u := terminalUI{backend: testApp(env, english), theme: tuiTheme{plain: true}}
				plan, problems, err := u.backend.importer.PlanRefresh(t.Context(), target.ID)
				if err != nil || len(problems) != 0 {
					t.Fatalf("刷新计划失败：%v，问题数 %d", err, len(problems))
				}
				doc := importDocument(english, importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: path}, plan.Items(), problems)
				for _, width := range []int{56, 76, 82} {
					check(u.documentText(doc, width))
				}
				if count, err := plan.Commit(); err != nil || count != 1 {
					t.Fatalf("刷新提交：%d, %v", count, err)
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
				if err != nil || library.Digest(data) != entry.Digest || entry.Name != name {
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
