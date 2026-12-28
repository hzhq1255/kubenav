package ns

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
)

type namespaceFixture struct {
	scopeErr  error
	env, name string
}

func (f *namespaceFixture) Scope() (string, error) { return "global", f.scopeErr }
func (f *namespaceFixture) Switch(string, string) (activation.NamespaceChange, error) {
	panic("菜单选择不得绕过目标复核")
}
func (f *namespaceFixture) SwitchSelected(env, name string, _ activation.NamespaceTarget) (activation.NamespaceChange, error) {
	f.env, f.name = env, name
	return activation.NamespaceChange{Name: "actual", Namespace: name}, nil
}

func TestScopeFailurePrecedesArgumentCount(t *testing.T) {
	for _, failure := range []error{nil, errors.New("invalid session")} {
		cmd := New(Options{Runtime: &namespaceFixture{scopeErr: failure}})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{"a", "b"})
		want := failure
		if want == nil {
			want = cli.ErrSyntax
		}
		if err := cmd.Execute(); err != want {
			t.Fatalf("err=%v want=%v", err, want)
		}
	}
}

func TestSelectedNamespaceUsesOriginalEnvironmentAndReportsOutputFailure(t *testing.T) {
	t.Setenv("KUBECONFIG", "original")
	f := &namespaceFixture{}
	failure := errors.New("output failed")
	cmd := New(Options{
		Runtime: f, Switcher: f,
		Choose: func(env string) (string, activation.NamespaceTarget, error) {
			if env != "original" {
				t.Fatalf("env=%q", env)
			}
			t.Setenv("KUBECONFIG", "changed")
			return "team", activation.NamespaceTarget{}, nil
		},
		Updated: func(change activation.NamespaceChange) error {
			if change.Name != "actual" || change.Namespace != "team" {
				t.Fatalf("change=%+v", change)
			}
			return failure
		},
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != failure || f.env != "original" || f.name != "team" {
		t.Fatalf("err=%v env=%q name=%q", err, f.env, f.name)
	}
}
