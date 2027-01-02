package commands

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestRootSchemaRegistration(t *testing.T) {
	root := newRoot(rootOptions{})
	var names []string
	for _, cmd := range root.Commands() {
		if flag := cmd.Flags().Lookup("schema"); flag != nil {
			if flag.Hidden || flag.DefValue != "false" || flag.Changed {
				t.Errorf("%s 的 --schema 应可见且默认关闭", cmd.Name())
			}
			names = append(names, cmd.Name())
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"current", "ls", "probe", "show"}) {
		t.Fatalf("注册了 --schema 的命令：%v", names)
	}
}

func TestRootCommandRouting(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	source := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, source, commandtest.Config("https://registry.example.invalid", "test-token"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "ls", source)
	entry := commandtest.Entries(t, env.Store)[0]

	help := invoke(t, "", "--help")
	if strings.Contains(help, "--context") || strings.Contains(help, "--timeout") {
		t.Fatal("顶层帮助不应展开子命令选项")
	}
	for _, part := range []string{"KubeNav", "kubenav import", "COMMAND --help", "kubenav probe", "$XDG_CONFIG_HOME/kswitch/config.json"} {
		if !strings.Contains(help, part) {
			t.Errorf("help missing %q: %q", part, help)
		}
	}
	for _, name := range []string{"--help", "-h"} {
		if got := invoke(t, "", name); got != help {
			t.Errorf("%s: unexpected help: %q", name, got)
		}
	}
	got := invoke(t, "", "ls")
	lines := strings.Split(got, "\n")
	if len(lines) < 5 || lines[0] != "Managed entries  1" ||
		strings.Join(strings.Fields(lines[1]), " ") != "NAME NAMESPACE AVAILABILITY" ||
		strings.Join(strings.Fields(lines[3]), " ") != "ls team unknown" ||
		!strings.HasSuffix(lines[4], "API Server: https://registry.example.invalid") || strings.Contains(got, "Global default:") {
		t.Errorf("registered command must take precedence over an entry named ls: %q", got)
	}
	for _, args := range [][]string{{"-e", "ls"}, {"--env", "ls"}, {"use", "--env", "ls"}} {
		if got, err := attempt("", args...); err == nil {
			t.Errorf("%v: old protocol accepted: %q", args, got)
		}
	}
	if got := invoke(t, "", "__complete", "ignored"); got != entry.ID+"\nls\n" {
		t.Errorf("completion with trailing arguments: %q", got)
	}
	for _, tt := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"-unknown"}, 1},
		{[]string{"unknown", "extra"}, 1},
		{[]string{"ls", "--unknown"}, 1},
		{[]string{"show", "ls", "extra"}, 1},
		{[]string{"edit", "ls", "extra"}, 1},
		{[]string{"rm", "ls", "extra"}, 1},
		{[]string{"backup"}, 1},
		{[]string{"current", "--prompt", "extra"}, 1},
		{[]string{"tui", "extra"}, 1},
	} {
		var out, stderr bytes.Buffer
		if got := Execute(tt.args, strings.NewReader("q\n"), &out, &stderr); got != tt.code {
			t.Errorf("%v: exit code = %d, want %d; stderr: %s", tt.args, got, tt.code, &stderr)
		}
	}
	if _, err := os.Lstat(filepath.Join(env.Home, ".kube", "config")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("routing checks must not change the global default: %v", err)
	}
}

func TestRootShellDataBypassesLanguageOnlyForExactCalls(t *testing.T) {
	env := commandtest.Isolate(t)
	source := filepath.Join(env.Home, "effective.yaml")
	clitest.Put(t, source, commandtest.Config("https://prompt.example.invalid", "test-token"))
	t.Setenv("KUBECONFIG", source)
	clitest.Put(t, env.SettingsPath, `{`)

	if got := invoke(t, "", "__command_metadata", "flags", "use"); got != "" {
		t.Errorf("unexpected completion metadata: %q", got)
	}

	if got := invoke(t, "", "__complete"); got != "" {
		t.Errorf("completion of empty library: %q", got)
	}
	if got := invoke(t, "", "current", "--prompt"); got != "shared\nshared\nteam\n" {
		t.Errorf("unexpected prompt data: %q", got)
	}
	for _, args := range [][]string{{"__complete", "extra"}, {"current", "--prompt", "extra"}, {"current"}, {"-e"}, {"help"}} {
		if _, err := attempt("", args...); err == nil || !strings.Contains(err.Error(), "invalid settings JSON") {
			t.Errorf("%v must read language preferences: %v", args, err)
		}
	}
}

func TestOfflineMetadata(t *testing.T) {
	for _, tc := range []struct {
		args string
		want string
	}{
		{"commands", "backup\ncurrent\nedit\nimport\nls\nns\npath\nprobe\nrepair\nrestore\nrm\nrun\nshell\nshow\ntui\nuse\n"},
		{"flags ls", "--context\n--group\n--namespace\n-o\n--output\n--schema\n--status\n--tag\n"},
		{"flags unknown", ""},
	} {
		var out bytes.Buffer
		if !writeMetadata(&out, strings.Fields("__command_metadata "+tc.args)) || out.String() != tc.want {
			t.Errorf("%s: %q", tc.args, out.String())
		}
	}
	for _, args := range []string{"", "ls", "other commands", "__command_metadata", "__command_metadata flags", "__command_metadata commands ls", "__command_metadata flags ls extra", "__command_metadata unknown ls"} {
		var out bytes.Buffer
		if writeMetadata(&out, strings.Fields(args)) || out.Len() != 0 {
			t.Errorf("不应截获 %q: %q", args, out.String())
		}
	}
}

func TestRootHelpIncludesEveryCommandOnce(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
		root := newRoot(rootOptions{})
		var out bytes.Buffer
		writeRootHelp(&out, lang, root)
		_, groups, ok := strings.Cut(out.String(), lang.Text("Switch and inspect"))
		if !ok {
			t.Fatal("缺少命令分组")
		}
		for _, cmd := range root.Commands() {
			if strings.Count(groups, "kubenav "+cmd.Name()+" ") != 1 {
				t.Errorf("帮助中命令缺失或重复：%q", cmd.Use)
			}
		}
	}
}

func TestCobraUseLiteralNamesAndSelectors(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	names := []string{"completion", "__completeNoDesc", "cur", "current", "use", "--help", "-e", "--env", "--", "--env=true"}
	for i, name := range names {
		source := filepath.Join(env.Home, name+".yaml")
		clitest.Put(t, source, commandtest.Config(fmt.Sprintf("https://cobra-%d.example.invalid", i), "synthetic-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, source)
	}
	paths := make(map[string]string, len(names))
	for _, entry := range commandtest.Entries(t, env.Store) {
		paths[entry.Name] = env.Store.Path(entry.ID)
	}
	defaultPath := filepath.Join(env.Home, ".kube", "config")
	for _, tt := range []struct {
		args []string
		name string
		pick bool
	}{
		{args: []string{"use", "completion"}, name: "completion"},
		{args: []string{"use", "__completeNoDesc"}, name: "__completeNoDesc"},
		{args: []string{"use", "cur"}, name: "cur"},
		{args: []string{"use", "current"}, name: "current"},
		{args: []string{"use", "--", "--help"}, name: "--help"},
		{args: []string{"use", "--", "--env=true"}, name: "--env=true"},
		{args: []string{"use", "--", "-e"}, name: "-e"},
		{args: []string{"use", "--", "--"}, name: "--"},
		{args: []string{"use", "--", "--env"}, name: "--env"},
		{args: []string{"use", "--"}, name: "use", pick: true},
		{name: "current", pick: true},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			input := ""
			if tt.pick {
				id := strings.TrimSuffix(filepath.Base(paths[tt.name]), ".yaml")
				input = id + "\n"
			}
			code := Execute(tt.args, strings.NewReader(input), &out, &stderr)
			if code != 0 || (!tt.pick && stderr.Len() != 0) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &stderr)
			}
			link, err := os.Readlink(defaultPath)
			if err != nil {
				t.Fatal(err)
			}
			want := paths[tt.name]
			if link != want || !strings.HasPrefix(out.String(), "Switched global default: "+tt.name+" (") {
				t.Fatalf("global output = %q, default = %q, want %q", &out, link, want)
			}
		})
	}
	if got := invoke(t, "", "current", "--prompt"); got != "current\nshared\nteam\n" {
		t.Errorf("current must take precedence over the entry: %q", got)
	}
}

func TestHelpFlagsTargetKnownCommand(t *testing.T) {
	commandtest.Isolate(t)
	for _, tt := range []struct {
		args []string
		want []string
	}{
		{[]string{"ls", "--help"}, []string{"kubenav ls [QUERY]", "List, search and filter managed contexts", "--output"}},
		{[]string{"ns", "-h"}, []string{"kubenav ns [NAMESPACE]", "Switch the effective namespace"}},
		{[]string{"use", "--help"}, []string{"kubenav use [NAME|ID]", "active session"}},
		{[]string{"--help"}, []string{"Common examples", "Switch and inspect"}},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			out := invoke(t, "", tt.args...)
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestCurrentGettersUseEffectiveConfig(t *testing.T) {
	env := commandtest.Isolate(t)
	path := filepath.Join(env.Home, "external.yaml")
	clitest.Put(t, path, strings.Replace(commandtest.Config("https://external.example.invalid", "test-token"), "user: operator, ", "", 1))
	t.Setenv("KUBECONFIG", path)
	for _, tc := range []struct{ flag, want string }{
		{"--get-config-name", "shared\n"},
		{"--get-context", "shared\n"},
		{"--get-user", "\n"},
		{"--get-cluster", "cluster\n"},
		{"--get-namespace", "team\n"},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := Execute([]string{"current", tc.flag}, strings.NewReader(""), &out, &stderr)
			if code != 0 || out.String() != tc.want || stderr.Len() != 0 {
				t.Errorf("exit %d, stdout %q, stderr %q; want stdout %q", code, &out, &stderr, tc.want)
			}
		})
	}
	t.Setenv("KUBECONFIG", filepath.Join(env.Home, "missing.yaml"))
	var out, stderr bytes.Buffer
	code := Execute([]string{"current", "--get-context"}, strings.NewReader(""), &out, &stderr)
	if code != 1 || out.Len() != 0 || stderr.Len() == 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want error only on stderr", code, &out, &stderr)
	}
}

func TestCobraCommandsPreserveSyntaxErrorsAndStreams(t *testing.T) {
	commandtest.Isolate(t)
	for _, args := range [][]string{
		{"help"}, {"help", "use"}, {"cur"}, {"-e"}, {"use", "-e"}, {"use", "--env"},
		{"current", "--", "--prompt"},
		{"current", "--get-context", "--get-user"},
		{"current", "--prompt", "--get-cluster"},
		{"use", "name", "-e"},
		{"use", "-e", "name", "--env"},
		{"--", "name"},
		{"completion", "zsh"},
		{"__completeNoDesc", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := Execute(args, strings.NewReader(""), &out, &stderr); code != 1 ||
				out.Len() != 0 || stderr.String() != "kubenav: "+cli.ErrSyntax.Error()+"\n" {
				t.Errorf("exit %d, stdout %q, stderr %q", code, &out, &stderr)
			}
		})
	}
}
