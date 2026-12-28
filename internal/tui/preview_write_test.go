package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestRemovalPreviewOmitsServerPath(t *testing.T) {
	env := isolate(t)
	const origin = "https://demo.example.invalid:6443"
	path := filepath.Join(env.home, "demo")
	data := config(origin+"/sensitive-marker", "test-token")
	put(t, path, data)
	invoke(t, "y\n", "import", "--no-edit", path)
	entry := entries(t, env.store)[0]
	a := newApp(env.home, env.store)
	a.lang = locale.English
	ui := &terminalUI{backend: a.tuiBackend(), theme: tuiTheme{plain: true}}
	for _, blocked := range []bool{false, true} {
		if blocked {
			invoke(t, "", "use", entry.ID)
		}
		plan, err := a.environment.PlanRemoval(entry.ID, "")
		if plan == nil || (err != nil) != blocked {
			t.Fatalf("blocked=%v: %v", blocked, err)
		}
		tui := ui.documentText(removalDocument(locale.English, plan.Preview(), !blocked), 120)
		for mode, text := range map[string]string{"TUI": tui} {
			if !strings.Contains(text, origin) || strings.Contains(text, "sensitive-marker") {
				t.Errorf("%s blocked=%v: 删除预览应仅显示 API 来源", mode, blocked)
			}
		}
		data, err := os.ReadFile(env.store.Path(entry.ID))
		if err != nil || storage.Digest(data) != entry.Digest || len(entries(t, env.store)) != 1 {
			t.Fatal("取消或拒绝删除后原件或目录发生变化")
		}
	}
}
