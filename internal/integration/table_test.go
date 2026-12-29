package integration_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCatalogListMarksGlobalDefaultNotSession(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, fixture := range []struct{ name, server string }{
		{"生产", "https://prod.example.invalid"},
		{"staging", "https://staging.example.invalid"},
	} {
		source := filepath.Join(env.Home, fixture.name+".yaml")
		clitest.Put(t, source, commandtest.Config(fixture.server, "test-only"))
		invoke(t, "y\n", "import", "--no-edit", "--name", fixture.name, source)
	}
	invoke(t, "", "use", "生产")
	session := strings.TrimSpace(invoke(t, "", "path", "staging"))
	t.Setenv("KUBECONFIG", session)

	for _, tt := range []struct{ locale, legend string }{{"en", "* = global default"}, {"zh-CN", "* 表示全局默认"}} {
		t.Run(tt.locale, func(t *testing.T) {
			clitest.Put(t, env.SettingsPath, `{"language":"`+tt.locale+`"}`)
			out := invoke(t, "", "ls")
			if !strings.Contains(out, "\n* 生产") || !strings.Contains(out, "\n  staging") ||
				!strings.Contains(out, "\n"+tt.legend+"\n") || strings.Count(out, "* ") != 2 {
				t.Fatalf("只应标记全局默认而非当前会话，并说明标记含义：\n%s", out)
			}
			if filtered := invoke(t, "", "ls", "staging"); !strings.Contains(filtered, "staging") || strings.Contains(filtered, "*") {
				t.Errorf("全局默认不在筛选结果中时不应标记其他行：\n%s", filtered)
			}
		})
	}

	for _, item := range commandtest.Entries(t, env.Store) {
		if out := invoke(t, "", "show", item.ID); !strings.Contains(out, item.ID) ||
			!strings.Contains(out, "shared") || !strings.Contains(out, "operator") {
			t.Errorf("show 应保留 ID、上下文和用户引用：\n%s", out)
		}
	}
}
