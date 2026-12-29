package integration_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
	"sigs.k8s.io/yaml"
)

func TestShellSelectionPreservesPipeAndRunRejectsMissingTarget(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("TMPDIR", env.Home)
	path := filepath.Join(env.Home, "echo.yaml")
	clitest.Put(t, path, commandtest.Config("https://echo.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", path)
	for _, selection := range []string{"", "1\n", "/echo\n1\n"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.WriteString(selection + "exit 37\n"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		args := []string{"shell", "--shell", "/bin/sh"}
		if selection == "" {
			args = append(args, "echo")
		}
		var out, diag bytes.Buffer
		code := commands.Execute(args, r, &out, &diag)
		r.Close()
		if code != 37 {
			t.Errorf("selection %q: exit %d, %s", selection, code, diag.String())
		}
	}
	for _, target := range []string{"echo", commandtest.Entries(t, env.Store)[0].ID} {
		var out, diag bytes.Buffer
		in := strings.NewReader("preserved")
		code := commands.Execute([]string{"run", "--", target, "--", "printf", "CHILD_STARTED"}, in, &out, &diag)
		if code != 1 || out.Len() != 0 || diag.Len() == 0 || in.Len() != len("preserved") {
			t.Errorf("ambiguous target %q: %d %q", target, code, out.String())
		}
	}
	other := filepath.Join(env.Home, "other.yaml")
	clitest.Put(t, other, commandtest.Config("https://other.invalid", "other"))
	invoke(t, "y\n", "import", "--no-edit", "--name=-other", other)
	if got := invoke(t, "", "run", "--", "-other", "--", "printf", "%s", "--help"); got != "--help" {
		t.Fatalf("escaped target: %q", got)
	}
}

func TestIsolatedRunAndMachineResults(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("TMPDIR", env.Home)
	source := filepath.Join(env.Home, "dev.yaml")
	clitest.Put(t, source, commandtest.Config("https://dev.example.invalid", "sensitive-example"))
	invoke(t, "y\n", "import", source, "--no-edit", "--name", "dev")
	invoke(t, "", "use", "dev")
	path := strings.TrimSuffix(invoke(t, "", "path", "dev"), "\n")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	var item map[string]any
	if err := json.Unmarshal([]byte(invoke(t, "", "ls", "dev", "-o", "json")), &rows); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(invoke(t, "", "show", "dev", "-o", "yaml")), &item); err != nil || len(rows) != 1 || !reflect.DeepEqual(item, rows[0]) {
		t.Fatalf("show differs from list: %v", err)
	}
	for _, args := range [][]string{{"run", "de", "--", "echo", "unexpected"}, {"run", "--", "echo"}, {"show", "de", "-o", "json"}, {"show", "-o", "yaml"}, {"path", "de"}, {"current", "--prompt", "-o", "json"}} {
		var out, diag bytes.Buffer
		input := strings.NewReader("preserve")
		if commands.Execute(args, input, &out, &diag) != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 8 {
			t.Fatalf("invalid request: %q", args)
		}
	}
	var out, diag bytes.Buffer
	status := commands.Execute([]string{"run", "dev", "-n", "temporary", "--", "/bin/sh", "-c", `printf '%s\n' "$KUBECONFIG"; cat; printf '%s' "$1" >&2; exit 37`, "sh", "--help"}, strings.NewReader("input"), &out, &diag)
	temp, body, _ := strings.Cut(out.String(), "\n")
	if status != 37 || body != "input" || diag.String() != "--help" || temp == path {
		t.Fatalf("child streams/status: %d %q", status, diag.String())
	}
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatal("copy leaked")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("managed file changed")
	}
	t.Setenv("KUBECONFIG", "relative path:other")
	if got := invoke(t, "", "path"); got != "relative path:other\n" {
		t.Fatal(got)
	}
}
