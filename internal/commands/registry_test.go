package commands

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestRootCommandRouting(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	source := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, source, commandtest.Config("https://registry.example.invalid", "test-token"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "ls", source)
	entry := commandtest.Entries(t, env.Store)[0]

	help := invoke(t, "", "--help")
	for _, part := range []string{"KubeNav", "kubenav import", "--context", "repeatable", "kubenav probe", "--timeout", "$XDG_CONFIG_HOME/kswitch/config.json"} {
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
