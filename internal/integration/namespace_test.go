package integration_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestNamespaceRoutingAndHelp(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	source := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, source, commandtest.Config("https://namespace.example.invalid", "test-only"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "ns", source)
	entry := commandtest.Entries(t, env.Store)[0]
	if got := invoke(t, "", "--help"); !strings.Contains(got, "kubenav ns [NAMESPACE]") {
		t.Errorf("ns missing from help: %q", got)
	}
	if got := invoke(t, "", "__command_metadata", "commands"); !strings.Contains(got, "\nns\n") {
		t.Errorf("ns missing from command metadata: %q", got)
	}
	var out, stderr bytes.Buffer
	if code := commands.Execute([]string{"ns"}, strings.NewReader(""), &out, &stderr); code != 1 ||
		out.Len() != 0 || !strings.Contains(stderr.String(), "specify a namespace with 'kubenav ns NAMESPACE'") {
		t.Fatalf("bare ns without input: exit %d, stdout %q, stderr %q", code, &out, &stderr)
	}
	if got := invoke(t, "", "path", "ns"); got != env.Store.Path(entry.ID)+"\n" {
		t.Errorf("unexpected session path: %q", got)
	}
	if got := invoke(t, "", "use", "ns"); !strings.HasPrefix(got, "Switched global default: ns (") {
		t.Errorf("entry named ns not reachable via use: %q", got)
	}
	if got := invoke(t, "", "ns", "backend"); !strings.HasPrefix(got, "Updated namespace: backend (ns)\n") {
		t.Errorf("unexpected namespace confirmation: %q", got)
	}
	if got := invoke(t, "", "current", "--prompt"); got != "ns\nshared\nbackend\n" {
		t.Errorf("unexpected effective configuration: %q", got)
	}
}

func TestNamespaceInvalidNameLocalized(t *testing.T) {
	env := commandtest.Isolate(t)
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	longName := strings.Repeat("a", 64)
	for _, tc := range []struct{ arg, want string }{
		{"", "命名空间不能为空。"},
		{"Bad_Name", `命名空间 "Bad_Name" 只能含小写字母、数字或连字符`},
		{longName, `命名空间 "` + longName + `" 不能超过 63 个字符。`},
	} {
		var out, stderr bytes.Buffer
		if code := commands.Execute([]string{"ns", tc.arg}, strings.NewReader(""), &out, &stderr); code != 1 ||
			out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("ns %q: exit %d, stdout %q, stderr %q; want %q", tc.arg, code, &out, &stderr, tc.want)
		}
	}
}
