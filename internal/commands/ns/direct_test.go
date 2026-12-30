package ns

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type directSwitcher struct {
	*namespaceFixture
	switchTo func(string, string) (activation.NamespaceChange, error)
}

func (s directSwitcher) Switch(env, name string) (activation.NamespaceChange, error) {
	return s.switchTo(env, name)
}

func TestNamespaceDirectSwitch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.yaml")
	t.Setenv("KUBECONFIG", path)
	var out, stderr bytes.Buffer
	switcher := directSwitcher{
		namespaceFixture: &namespaceFixture{},
		switchTo: func(env, namespace string) (activation.NamespaceChange, error) {
			if env != path || namespace != "team-a" {
				t.Fatalf("Switch(%q, %q), want (%q, %q)", env, namespace, path, "team-a")
			}
			return activation.NamespaceChange{Name: "production\nentry", ID: "test-id", Namespace: "team-a"}, nil
		},
	}
	cmd := New(Options{Runtime: switcher, Switcher: switcher, Output: output.New(&out, nil, locale.English)})
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"team-a"})
	if err := cmd.Execute(); err != nil ||
		!strings.HasPrefix(out.String(), "Updated namespace: team-a (production�entry)\n") ||
		!strings.Contains(out.String(), "shared managed entry") || stderr.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q, error %v", &out, &stderr, err)
	}
}
