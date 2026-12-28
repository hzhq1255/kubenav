package shell

import (
	"errors"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
)

type scope string

func (s scope) Scope() (string, error) { return string(s), nil }

func TestShellRejectsInvalidNamespaceBeforeScope(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-n", "Bad_Name"}, `namespace "Bad_Name" must be lowercase alphanumeric or '-', starting and ending alphanumeric`},
		{[]string{"--namespace="}, "namespace must not be empty"},
	} {
		// 不注入运行时、选择器和启动函数，确保校验先于所有会话操作。
		cmd := New(Options{})
		cmd.SetArgs(tc.args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		if err := cmd.Execute(); err == nil || err.Error() != tc.want {
			t.Fatalf("args=%q err=%v", tc.args, err)
		}
	}
}

func TestShellRejectsNestedLaunchBeforeSelection(t *testing.T) {
	for _, tc := range []struct {
		scope scope
		want  string
	}{
		{"run", "cannot start shell inside run"},
		{"session", "exit the session before specifying --shell"},
		{"global", cli.ErrSyntax.Error()},
	} {
		cmd := New(Options{Runtime: tc.scope})
		cmd.SetArgs([]string{"--shell="})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		if err := cmd.Execute(); err == nil || err.Error() != tc.want {
			t.Fatalf("scope=%s err=%v", tc.scope, err)
		}
	}
}

func TestShellPassesViewedTargetAndExecutable(t *testing.T) {
	target := activation.ViewedTarget("id", "demo", "digest")
	status := errors.New("shell status")
	for _, tc := range []struct{ env, explicit, want string }{
		{"", "", "/bin/sh"}, {"/bin/zsh", "", "/bin/zsh"}, {"/bin/zsh", "custom shell", "custom shell"},
	} {
		t.Setenv("SHELL", tc.env)
		cmd := New(Options{
			Runtime: scope("global"),
			Choose: func(query, title string) (activation.SwitchTarget, error) {
				if query != "demo" || title != "Current session · Choose a context" {
					t.Fatalf("query=%q title=%q", query, title)
				}
				return target, nil
			},
			Launch: func(kind string, got activation.SwitchTarget, ns string, argv []string) error {
				if kind != "session" || got != target || ns != "team" || !slices.Equal(argv, []string{tc.want, "-i"}) {
					t.Fatalf("kind=%q ns=%q argv=%q", kind, ns, argv)
				}
				return status
			},
		})
		args := []string{"demo", "--namespace", "team"}
		if tc.explicit != "" {
			args = append(args, "--shell", tc.explicit)
		}
		cmd.SetArgs(args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		if err := cmd.Execute(); err != status {
			t.Fatalf("err=%v", err)
		}
	}
}
