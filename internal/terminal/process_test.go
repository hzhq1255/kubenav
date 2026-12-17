package terminal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/library"
	"sigs.k8s.io/yaml"
)

type failedAttachment struct {
	activation.Runtime
	failure error
}

func (r failedAttachment) Attach(library.Lease, int) error { return r.failure }

func TestChildLaunchFailuresAndCleanup(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	source := filepath.Join(env.home, "prod.yaml")
	put(t, source, config("https://prod.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", source)
	id := entries(t, env.store)[0].ID
	a := testApp(env, english)
	failure := errors.New("owner update failed")
	a.runtime = failedAttachment{a.runtime, failure}
	if err := a.launch("run", id, "", []string{"/bin/sleep", "10"}); !errors.Is(err, failure) {
		t.Fatalf("unexpected attach error: %v", err)
	}
	for _, args := range [][]string{
		{"shell", "prod", "--shell", ""}, {"shell", "prod", "extra"}, {"shell", "missing"},
		{"run", "prod", "-n", "Bad_Name", "--", "true"}, {"run", "prod", "--", filepath.Join(env.home, "missing")},
		{"path", "one", "two"},
	} {
		if _, err := attempt("", args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if files, err := filepath.Glob(filepath.Join(env.home, "kubenav-*")); err != nil || len(files) > 0 {
		t.Fatalf("leaked copy: %v %v", files, err)
	}
	if got := invoke(t, "", "run", id, "--", "printf", "%s", "--help"); got != "--help" {
		t.Fatalf("child arguments: %q", got)
	}
	for _, status := range []int{0, 37} {
		var out, diag bytes.Buffer
		code := Execute([]string{"run", "prod", "--", "/bin/sh", "-ec", `
			printf '%s' "$KUBECONFIG"
			printf 'foreign' > "$KUBECONFIG.other"
			mv "$KUBECONFIG.other" "$KUBECONFIG"
			exit "$1"`, "sh", fmt.Sprint(status)}, strings.NewReader(""), &out, &diag)
		data, err := os.ReadFile(out.String())
		if err != nil || string(data) != "foreign" || code != max(status, 1) || diag.Len() == 0 {
			t.Fatalf("cleanup lost status or replacement: %d %v %s", code, err, diag.String())
		}
	}
}

func TestShellSelectionPreservesPipeAndRunRejectsMissingTarget(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	path := filepath.Join(env.home, "echo.yaml")
	put(t, path, config("https://echo.invalid", "synthetic"))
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
		code := Execute(args, r, &out, &diag)
		r.Close()
		if code != 37 {
			t.Errorf("selection %q: exit %d, %s", selection, code, diag.String())
		}
	}
	for _, target := range []string{"echo", entries(t, env.store)[0].ID} {
		var out, diag bytes.Buffer
		in := strings.NewReader("preserved")
		code := Execute([]string{"run", "--", target, "--", "printf", "CHILD_STARTED"}, in, &out, &diag)
		if code != 1 || out.Len() != 0 || diag.Len() == 0 || in.Len() != len("preserved") {
			t.Errorf("ambiguous target %q: %d %q", target, code, out.String())
		}
	}
	other := filepath.Join(env.home, "other.yaml")
	put(t, other, config("https://other.invalid", "other"))
	invoke(t, "y\n", "import", "--no-edit", "--name=-other", other)
	if got := invoke(t, "", "run", "--", "-other", "--", "printf", "%s", "--help"); got != "--help" {
		t.Fatalf("escaped target: %q", got)
	}
}

func TestIsolatedRunAndMachineResults(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	source := filepath.Join(env.home, "dev.yaml")
	put(t, source, config("https://dev.example.invalid", "sensitive-example"))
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
		if Execute(args, input, &out, &diag) != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 8 {
			t.Fatalf("invalid request: %q", args)
		}
	}
	var out, diag bytes.Buffer
	status := Execute([]string{"run", "dev", "-n", "temporary", "--", "/bin/sh", "-c", `printf '%s\n' "$KUBECONFIG"; cat; printf '%s' "$1" >&2; exit 37`, "sh", "--help"}, strings.NewReader("input"), &out, &diag)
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
