package ns

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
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

type failedOutput struct {
	text bytes.Buffer
	err  error
}

func (w *failedOutput) Write(p []byte) (int, error) {
	n, _ := w.text.Write(p)
	return n, w.err
}

func TestSelectedNamespaceUsesOriginalEnvironmentAndReportsOutputFailure(t *testing.T) {
	t.Setenv("KUBECONFIG", "original")
	f := &namespaceFixture{}
	failure := errors.New("output failed")
	out := &failedOutput{err: failure}
	cmd := New(Options{
		Runtime: f, Switcher: f,
		Choose: func(env string) (string, activation.NamespaceTarget, error) {
			if env != "original" {
				t.Fatalf("env=%q", env)
			}
			t.Setenv("KUBECONFIG", "changed")
			return "team", activation.NamespaceTarget{}, nil
		},
		Output: output.New(out, nil, i18n.English),
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); !errors.Is(err, failure) || err.Error() != "namespace updated, but could not display the result" || f.env != "original" || f.name != "team" {
		t.Fatalf("err=%v env=%q name=%q", err, f.env, f.name)
	}
	if got := out.text.String(); got != "Updated namespace: team (actual)\n" {
		t.Fatalf("输出失败后不应继续写入：%q", got)
	}
}

func TestNamespaceResultScope(t *testing.T) {
	for local, note := range map[bool]string{
		true:  "Only this session was updated.",
		false: "This updates the shared managed entry for all terminals that use it.",
	} {
		var out bytes.Buffer
		f := &namespaceFixture{}
		cmd := New(Options{Runtime: f, Switcher: f, Output: output.New(&out, nil, i18n.English), Local: local,
			Choose: func(string) (string, activation.NamespaceTarget, error) {
				return "team", activation.NamespaceTarget{}, nil
			},
		})
		cmd.SetArgs([]string{})
		if err := cmd.Execute(); err != nil || out.String() != "Updated namespace: team (actual)\n"+note+"\n" {
			t.Fatalf("local=%v err=%v output=%q", local, err, out.String())
		}
	}
}
