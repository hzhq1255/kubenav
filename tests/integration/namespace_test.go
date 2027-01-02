package integration_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/wiring"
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
	if got := invoke(t, "", "ns", "--help"); !strings.Contains(got, "kubenav ns [NAMESPACE]") {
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
	source := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, source, commandtest.Config("https://namespace.example.invalid", "test-only"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "demo", source)
	invoke(t, "", "use", "demo")
	longName := strings.Repeat("a", 64)
	for _, tc := range []struct{ arg, en, zh string }{
		{"", "namespace must not be empty", "命名空间不能为空。"},
		{"Bad_Name", `namespace "Bad_Name" must be lowercase alphanumeric or '-', starting and ending alphanumeric`, `命名空间 "Bad_Name" 只能含小写字母、数字或连字符，且首尾必须是字母或数字。`},
		{"a\"\n\x1b", `namespace "a\"\n\x1b" must be lowercase alphanumeric or '-', starting and ending alphanumeric`, `命名空间 "a\"\n\x1b" 只能含小写字母、数字或连字符，且首尾必须是字母或数字。`},
		{longName, `namespace "` + longName + `" must be at most 63 characters`, `命名空间 "` + longName + `" 不能超过 63 个字符。`},
	} {
		for lang, want := range map[string]string{"en": tc.en, "zh-CN": tc.zh} {
			clitest.Put(t, env.SettingsPath, `{"language":"`+lang+`"}`)
			for _, args := range [][]string{
				{"ns", tc.arg},
				{"run", "-n", tc.arg, "missing", "--", "unused"},
				{"shell", "--namespace=" + tc.arg, "missing"},
			} {
				var out, stderr bytes.Buffer
				if code := commands.Execute(args, strings.NewReader(""), &out, &stderr); code != 1 ||
					out.Len() != 0 || !strings.Contains(stderr.String(), want) {
					t.Errorf("%s %q: exit %d, stdout %q, stderr %q; want %q", lang, args, code, &out, &stderr, want)
				}
			}
		}
	}
	if got := invoke(t, "", "current", "--get-namespace"); got != "team\n" {
		t.Errorf("namespace changed after invalid input: %q", got)
	}
}

type menuConfirmation func()

func (confirm menuConfirmation) Read(p []byte) (int, error) {
	confirm()
	return copy(p, "\n"), io.EOF
}

func TestNumberedNamespaceRejectsStaleCopy(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("TMPDIR", env.Home)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		data := strings.Replace(commandtest.Config("https://"+name+".invalid", "test"), "namespace: team", "namespace: team-"+name, 1)
		data = strings.Replace(data, `user: {token: "test"}`, `user: {exec: {command: unused, apiVersion: client.authentication.k8s.io/v1, interactiveMode: Never}}`, 1)
		clitest.Put(t, path, data)
		invoke(t, "y\n", "import", "--no-edit", path)
	}
	invoke(t, "", "use", "alpha")
	a := wiring.Bind(env.Home, env.Store).Runtime
	id := a.DefaultID()
	l, err := a.Open("run", activation.SwitchTarget{ID: id}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBENAV_SESSION", l.ID)
	t.Setenv("KUBECONFIG", l.Path)
	var out, diag bytes.Buffer
	var switched []byte
	// Peek 先拿到编号；读取该行的换行符时，另一调用已在同一副本切换。
	in := io.MultiReader(strings.NewReader("2"), menuConfirmation(func() {
		if !strings.Contains(diag.String(), "2. * team-alpha") {
			t.Fatalf("unexpected menu: %s", diag.String())
		}
		invoke(t, "", "use", "beta")
		switched, err = os.ReadFile(l.Path)
		if err != nil {
			t.Fatal(err)
		}
	}))
	code := commands.Execute([]string{"ns"}, in, &out, &diag)
	after, err := os.ReadFile(l.Path)
	if err != nil || code != 1 || !strings.Contains(diag.String(), "re-run ns") || out.Len() != 0 || !bytes.Equal(after, switched) || a.DefaultID() != id {
		t.Fatalf("stale selection: status=%d, %s %s, read=%v", code, out.String(), diag.String(), err)
	}
	if got := invoke(t, "", "current", "--get-namespace"); got != "team-beta\n" {
		t.Fatal(got)
	}
}
