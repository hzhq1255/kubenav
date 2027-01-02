package integration_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestTargetMatchingHelp(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	t.Setenv("NO_COLOR", "1")
	if err := os.Remove(env.SettingsPath); err != nil {
		t.Fatal(err)
	}
	if out := invoke(t, "", "path", "--help"); !strings.Contains(clitest.WithoutWhitespace(out), "uniqueexactname") {
		t.Fatalf("path --help: %s", out)
	}
	if _, err := os.Stat(env.SettingsPath); !os.IsNotExist(err) {
		t.Fatalf("path --help initialized settings: %v", err)
	}
	for _, tc := range []struct{ lang, fuzzy, exact string }{
		{"zh-CN", "模糊搜索（含标签）", "完整 ID 或唯一精确名称（区分大小写）"},
		{"en", "fuzzy search (including tags)", "full ID or a unique exact name (case-sensitive)"},
	} {
		clitest.Put(t, env.SettingsPath, `{"language":"`+tc.lang+`"}`)
		for _, cmd := range []string{"", "use", "run", "show", "probe"} {
			args := strings.Fields(cmd + " --help")
			out := clitest.WithoutWhitespace(invoke(t, "", args...))
			if cmd == "" && (strings.Contains(out, clitest.WithoutWhitespace(tc.fuzzy)) || strings.Contains(out, clitest.WithoutWhitespace(tc.exact))) ||
				cmd == "use" && !strings.Contains(out, clitest.WithoutWhitespace(tc.fuzzy)) ||
				cmd != "" && cmd != "use" && !strings.Contains(out, clitest.WithoutWhitespace(tc.exact)) ||
				(cmd == "show" || cmd == "probe") && (!strings.Contains(out, "JSON") || !strings.Contains(out, "YAML")) {
				t.Errorf("%s %v: %s", tc.lang, args, out)
			}
		}
	}

	// prod 仅为 Alpha 的标签。另一个 Alpha 导入后，名称也不能用于自动选择。
	var id string
	for _, entry := range commandtest.Entries(t, env.Store) {
		if entry.Name == "Alpha" {
			id = entry.ID
		}
	}
	for _, cmd := range []string{"use", "show"} {
		if out := invoke(t, "", cmd, "prod"); id == "" || !strings.Contains(out, id) {
			t.Fatalf("%s prod: %s", cmd, out)
		}
	}
	other := filepath.Join(env.Home, "other.yaml")
	clitest.Put(t, other, commandtest.NamedConfig("other", "https://other.invalid", ""))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Alpha", other)
	for _, query := range []string{"prod", "Alpha", "beta"} {
		for _, args := range [][]string{{"run", query, "--", "/bin/echo", "started"}, {"path", query},
			{"show", query, "-o", "json"}, {"show", query, "-o", "yaml"}} {
			var out, diag bytes.Buffer
			if code := commands.Execute(args, strings.NewReader("1\n"), &out, &diag); code != 1 || out.Len() != 0 || diag.Len() == 0 {
				t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, out.String(), diag.String())
			}
		}
	}
	var out, diag bytes.Buffer
	if code := commands.Execute([]string{"use", "Alpha"}, strings.NewReader("q\n"), &out, &diag); code != 2 || out.Len() != 0 {
		t.Fatalf("use Alpha: code=%d stderr=%q", code, diag.String())
	}
	if got := invoke(t, "", "run", id, "--", "/bin/echo", "started"); got != "started\n" {
		t.Fatalf("run by ID: %q", got)
	}
}

func invokePath(t *testing.T, name string) string {
	t.Helper()
	return strings.TrimSuffix(invoke(t, "", "path", name), "\n")
}

func TestFirstAdoptionGuide(t *testing.T) {
	env := commandtest.Isolate(t)
	config := filepath.Join(env.Home, ".kube", "config")
	source := commandtest.NamedConfig("dev", "https://dev.invalid", "team")
	clitest.Put(t, config, source)
	private := t.TempDir()
	backup, original := filepath.Join(private, "backup"), filepath.Join(private, "original")
	check := func(path string) {
		t.Helper()
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("expected regular file %s: %v", path, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != source {
			t.Fatalf("original changed: %s (%v)", path, err)
		}
	}
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Put(t, backup, string(data))
	invoke(t, "y\n", "import", "--context", "dev", "--name", "my-dev", "--no-edit", config)
	managed := invokePath(t, "my-dev")
	check(config)
	if _, code := execute("", "use", "my-dev"); code != 1 {
		t.Fatal("use overwrote a regular file")
	}
	check(config)
	if err := os.Rename(config, original); err != nil {
		t.Fatal(err)
	}
	invoke(t, "", "use", "my-dev")
	if link, err := os.Readlink(config); err != nil || link != managed {
		t.Fatalf("default link: %q (%v)", link, err)
	}
	if invoke(t, "", "current", "--get-config-name") != "my-dev\n" || invoke(t, "", "current", "--get-context") != "dev\n" {
		t.Fatal("managed entry is not active")
	}
	check(original)
	check(backup)
	if err := os.Rename(original, config); err != nil {
		t.Fatal(err)
	}
	check(config)
	if invoke(t, "", "current", "--get-config-name") != "dev\n" || invokePath(t, "my-dev") != managed {
		t.Fatal("rollback did not restore the external entry and retain the managed entry")
	}
}
