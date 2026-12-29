package integration_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestRemovePreviewAndGlobalGuard(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"keep", "delete"} {
		path := filepath.Join(env.Home, name)
		clitest.Put(t, path, commandtest.Config("https://"+name+".example.invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", path)
	}
	all := commandtest.Entries(t, env.Store)
	invoke(t, "", "use", "keep")
	if out, code := execute("y\n", "rm", "keep"); code != 1 || !strings.Contains(out, "global default") || strings.Contains(out, "[y/N]") {
		t.Fatalf("global removal guard: %v\n%s", code, out)
	}
	item := all[slices.IndexFunc(all, func(e model.Entry) bool { return e.Name == "delete" })]
	target := env.Store.Path(item.ID)
	alias := filepath.Join(env.Home, "shell-alias")
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", filepath.Join(env.Home, "missing")+":"+alias)
	out, code := execute("n\n", "rm", item.ID)
	if code != 2 || !strings.Contains(out, "Referenced by this session's KUBECONFIG") ||
		!strings.Contains(out, target) || !strings.Contains(out, alias) {
		t.Fatalf("cancellation or reference preview: %v\n%s", code, out)
	}
	if all := commandtest.Entries(t, env.Store); len(all) != 2 {
		t.Fatal("cancelled delete changed directory")
	}
	invoke(t, "y\n", "rm", item.ID)
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed credential file still present: %v", err)
	}
	if all := commandtest.Entries(t, env.Store); len(all) != 1 || all[0].Name != "keep" {
		t.Fatal("delete affected the wrong entries")
	}
}

func TestCLIRemovalPreviewOmitsServerPath(t *testing.T) {
	env := commandtest.Isolate(t)
	const origin = "https://demo.example.invalid:6443"
	path := filepath.Join(env.Home, "demo")
	data := commandtest.Config(origin+"/sensitive-marker", "test-token")
	clitest.Put(t, path, data)
	invoke(t, "y\n", "import", "--no-edit", path)
	entry := commandtest.Entries(t, env.Store)[0]
	runtime := wiring.Bind(env.Home, env.Store).Runtime
	for _, blocked := range []bool{false, true} {
		if blocked {
			invoke(t, "", "use", entry.ID)
		}
		cli, code := execute("n\n", "rm", entry.ID)
		if (blocked && code != 1) || (!blocked && code != 2) {
			t.Fatalf("blocked=%v: %v", blocked, code)
		}
		plan, err := runtime.PlanRemoval(entry.ID, "")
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
