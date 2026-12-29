package commands

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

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
