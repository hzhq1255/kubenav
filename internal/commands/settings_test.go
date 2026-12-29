package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

const defaultSettings = "{\n  \"language\": \"zh-CN\"\n}\n"

func TestSettingsUseXDGAndKeepExistingFiles(t *testing.T) {
	env := commandtest.Isolate(t)
	xdg := filepath.Join(env.Home, "preferences")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	path := filepath.Join(xdg, "kswitch", storage.SettingsFilename)
	if out := invoke(t, "", "__complete"); out != "" {
		t.Fatalf("unexpected completions for empty library: %q", out)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shell completion created settings: %v", err)
	}
	if out := invoke(t, "", "--help"); !strings.Contains(out, "查看实际生效的配置") ||
		!strings.Contains(out, "~/.config/kswitch/config.json") ||
		!strings.Contains(out, "$XDG_CONFIG_HOME/kswitch/config.json）中设置 language") ||
		strings.Contains(out, "--lang") {
		t.Fatalf("unexpected help:\n%s", out)
	}
	assertUnchanged := func(want string) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("settings were modified: %q, %v", got, err)
		}
	}
	assertUnchanged(defaultSettings)

	const existing = "{\n  \"language\": \"en\",\n  \"custom\": {\"keep\": true}\n}\n"
	clitest.Put(t, path, existing)
	if out := invoke(t, "", "--help"); !strings.Contains(out, "Show the effective kubeconfig") {
		t.Fatalf("did not apply saved language:\n%s", out)
	}
	assertUnchanged(existing)
	if out, err := attempt("", "tui"); err == nil || err.Error() != "tui requires an interactive terminal" {
		t.Fatalf("TUI did not pick saved English: %q, %v", out, err)
	}

	for _, malformed := range []string{`{"language":`, `{"language":"fr"}`, `null`} {
		clitest.Put(t, path, malformed)
		if _, err := attempt("", "ls"); err == nil || !strings.Contains(err.Error(), storage.SettingsFilename) {
			t.Fatalf("missing configuration error: %v", err)
		}
		assertUnchanged(malformed)
	}
	if _, err := os.Lstat(filepath.Join(env.Root, storage.SettingsFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("KUBENAV_HOME unexpectedly contains preferences: %v", err)
	}
}
