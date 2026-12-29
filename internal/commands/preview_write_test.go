package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCLIRemovalPreviewOmitsServerPath(t *testing.T) {
	env := commandtest.Isolate(t)
	const origin = "https://demo.example.invalid:6443"
	path := filepath.Join(env.Home, "demo")
	data := commandtest.Config(origin+"/sensitive-marker", "test-token")
	clitest.Put(t, path, data)
	invoke(t, "y\n", "import", "--no-edit", path)
	entry := commandtest.Entries(t, env.Store)[0]
	a := newApp(env.Home, env.Store)
	a.lang = locale.English
	for _, blocked := range []bool{false, true} {
		if blocked {
			invoke(t, "", "use", entry.ID)
		}
		cli, err := attempt("n\n", "rm", entry.ID)
		if err == nil || errors.Is(err, interaction.ErrCancelled) == blocked {
			t.Fatalf("blocked=%v: %v", blocked, err)
		}
		plan, err := a.environment.PlanRemoval(entry.ID, "")
		if plan == nil || (err != nil) != blocked {
			t.Fatalf("blocked=%v: %v", blocked, err)
		}
		for mode, text := range map[string]string{"CLI": cli} {
			if !strings.Contains(text, origin) || strings.Contains(text, "sensitive-marker") {
				t.Errorf("%s blocked=%v: 删除预览应仅显示 API 来源", mode, blocked)
			}
		}
		data, err := os.ReadFile(env.Store.Path(entry.ID))
		if err != nil || storage.Digest(data) != entry.Digest || len(commandtest.Entries(t, env.Store)) != 1 {
			t.Fatal("取消或拒绝删除后原件或目录发生变化")
		}
	}
}
