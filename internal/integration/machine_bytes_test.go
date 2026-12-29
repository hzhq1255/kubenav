package integration_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestShortcutEnvironmentProtocol(t *testing.T) {
	env := commandtest.Isolate(t)
	source := filepath.Join(env.Home, "dev.yaml")
	clitest.Put(t, source, commandtest.Config("https://dev.invalid", "test-only"))
	invoke(t, "y\n", "import", "--no-edit", source)
	path := env.Store.Path(commandtest.Entries(t, env.Store)[0].ID)
	for _, tc := range []struct {
		args  []string
		input string
		code  int
		want  string
	}{
		{[]string{"select", "dev"}, "", 0, path + "\n"},
		{[]string{"select"}, "1\n", 0, path + "\n"},
		{[]string{"select"}, "q\n", 2, ""},
		{[]string{"select", "--bad"}, "", 1, ""},
		{[]string{"select", "dev", "extra"}, "", 1, ""},
		{[]string{"unset"}, "", 0, ""},
		{[]string{"unset", "dev"}, "", 1, ""},
		{[]string{"unknown"}, "", 1, ""},
		{nil, "", 1, ""},
	} {
		var out, diag bytes.Buffer
		code := commands.Execute(append([]string{"__kn_env"}, tc.args...), strings.NewReader(tc.input), &out, &diag)
		if code != tc.code || out.String() != tc.want || (tc.input != "" || code != 0) && diag.Len() == 0 {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", tc.args, code, out.String(), diag.String())
		}
	}
}

// 固定 v0.1.1 的字节，而不是用活动 Cobra 注册或生产 display 函数计算期望值。
func TestV011MachineOutputBytes(t *testing.T) {
	env := commandtest.Isolate(t)
	clitest.AllowColor(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	root := filepath.Join(env.Home, "library space\n第二行")
	t.Setenv("KUBENAV_HOME", root)
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	check := func(wantCode int, want string, input string, args ...string) {
		t.Helper()
		var stdout clitest.TTY
		var stderr bytes.Buffer
		code := commands.Execute(args, strings.NewReader(input), &stdout, &stderr)
		if code != wantCode || stdout.String() != want || code == 0 && stderr.Len() != 0 ||
			code != 0 && !strings.Contains(stderr.String(), "kubenav:") {
			t.Fatalf("%v: code=%d want %d, stdout=%q want %q, stderr=%q", args, code, wantCode, stdout.String(), want, stderr.String())
		}
	}
	check(0, "", "", "__complete")
	// 新增 repair、probe 输出选项和四个查询命令的 --schema，其余行保持原样。
	check(0, "backup\ncurrent\nedit\nimport\nls\nns\npath\nprobe\nrepair\nrestore\nrm\nrun\nshell\nshow\ntui\nuse\n", "", "__command_metadata", "commands")
	for name, want := range map[string]string{
		"current": "--get-cluster\n--get-config-name\n--get-context\n--get-namespace\n--get-user\n-o\n--output\n--schema\n",
		"import":  "--all-contexts\n--context\n--description\n--group\n--legacy\n--name\n--no-edit\n--refresh\n--remote-path\n--ssh\n--tags\n",
		"ls":      "--context\n--group\n--namespace\n-o\n--output\n--schema\n--status\n--tag\n",
		"probe":   "--all\n-o\n--output\n--schema\n--timeout\n",
		"repair":  "--from\n",
		"restore": "--to\n",
		"use":     "",
		"run":     "-n\n--namespace\n",
		"shell":   "-n\n--namespace\n--shell\n",
		"show":    "-o\n--output\n--schema\n",
		"ns":      "",
		"other":   "",
	} {
		check(0, want, "", "__command_metadata", "flags", name)
	}
	source := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, source, strings.Replace(commandtest.Config("https://example.invalid", "unused"),
		`{cluster: cluster, user: operator, namespace: team}`, `{cluster: cluster}`, 1))
	invoke(t, "y\n", "import", "--no-edit", "--name", "e\u0301环境\t[red]", source)
	entry := commandtest.Entries(t, store)[0]
	path := store.Path(entry.ID)
	check(1, "", "", "__kn_env", "select", entry.ID)
	for _, ws := range []string{"", "1", "tty"} {
		t.Setenv("_KSWITCH_ZSH_WRAPPER", ws)
		check(0, path+"\n", "", "path", entry.ID)
		check(1, "", "", "-e", entry.ID)
		check(1, "", "", "use", "--env", entry.ID)
		check(1, "", "", "-e", "missing")
		check(1, "", "q\n", "-e")
	}
	check(0, entry.ID+"\ne\u0301环境�[red]\n", "", "__complete")
	check(0, entry.ID+"\ne\u0301环境�[red]\n", "", "__complete", "ignored")
	t.Setenv("KUBECONFIG", path)
	for option, want := range map[string]string{
		"--prompt":          "e\u0301环境�[red]\nshared\ndefault\n",
		"--get-config-name": "e\u0301环境�[red]\n",
		"--get-context":     "shared\n",
		"--get-user":        "\n",
		"--get-cluster":     "cluster\n",
		"--get-namespace":   "default\n",
	} {
		check(0, want, "", "current", option)
	}
	t.Setenv("KUBECONFIG", source)
	// v0.1.1 的实际读取层已将未设置的命名空间归一化为 default。
	check(0, "shared\nshared\ndefault\n", "", "current", "--prompt")
	check(0, "default\n", "", "current", "--get-namespace")
	check(0, "\n", "", "current", "--get-user")
	if got := invoke(t, "", "current"); !strings.Contains(got, "Namespace: default (implicit)") {
		t.Fatalf("仅人读详情标注隐式命名空间：%q", got)
	}
	t.Setenv("KUBECONFIG", filepath.Join(env.Home, "missing"))
	check(1, "", "", "current", "--prompt")
	check(1, "", "", "current", "--get-user")
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	check(1, "", "", "-e", entry.ID)
}
