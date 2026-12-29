package selector_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/wiring"
)

func isolatedLibrary(t *testing.T) wiring.Services {
	t.Helper()
	home := t.TempDir()
	root := filepath.Join(home, "library")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("KUBENAV_HOME", root)
	t.Setenv("KSWITCH_HOME", "")
	t.Setenv("KUBECONFIG", "")
	t.Setenv("KUBENAV_SESSION", "")
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
	services, err := wiring.New(home, root)
	if err != nil {
		t.Fatal(err)
	}
	return services
}

func invoke(t *testing.T, input string, args ...string) {
	t.Helper()
	var out bytes.Buffer
	if status := commands.Execute(args, strings.NewReader(input), &out, &out); status != 0 {
		t.Fatalf("%v 退出码 %d：%s", args, status, out.String())
	}
}

func importContext(t *testing.T, name, context, server string) {
	t.Helper()
	// 同名 context 也要保留独立来源，避免第二次导入被识别为刷新。
	path := filepath.Join(t.TempDir(), context+".yaml")
	data := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %[1]q
clusters:
- name: cluster
  cluster: {server: %[2]q}
users:
- name: operator
  user: {token: "test-token"}
contexts:
- name: %[1]q
  context: {cluster: cluster, user: operator, namespace: team}
`, context, server)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
}
