package terminal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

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
