package ls

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
)

func TestListMachineOutputEmptyAndInvalid(t *testing.T) {
	list := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmd := New(Options{Directory: emptyLibrary{}, Defaults: emptyLibrary{}, Lang: locale.English, Out: &out})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(append([]string{}, args...))
		err := cmd.Execute()
		return out.String(), err
	}
	if out, err := list("-o", "json"); err != nil || out != "[]\n" {
		t.Fatalf("empty library should be an empty JSON array, got %q", out)
	}
	if out, err := list("-o", "yaml"); err != nil || out != "[]\n" {
		t.Fatalf("empty library should be an empty YAML sequence, got %q", out)
	}
	if out, err := list("-o", "xml"); err == nil || !strings.Contains(err.Error(), "unsupported output format") {
		t.Fatalf("invalid format: %v\n%s", err, out)
	}
	if out, err := list(); err != nil || !strings.Contains(out, "The library is empty") || strings.Contains(out, `"id"`) {
		t.Fatalf("table output should keep the human empty state:\n%s", out)
	}
}
