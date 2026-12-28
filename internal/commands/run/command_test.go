package run

import (
	"errors"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
)

func TestRunPreservesChildArgumentsAndStatus(t *testing.T) {
	status := errors.New("child status")
	for _, name := range []string{"demo", "-demo"} {
		t.Run(name, func(t *testing.T) {
			child := []string{"program", "--namespace", "child", "", "a b", "--"}
			calls := 0
			cmd := New(Options{
				Exact: func(query string) (string, error) {
					if query != name {
						t.Fatalf("query=%q", query)
					}
					return "id", nil
				},
				Launch: func(scope string, target activation.SwitchTarget, ns string, argv []string) error {
					calls++
					if scope != "run" || target.ID != "id" || ns != "team" || !slices.Equal(argv, child) {
						t.Fatalf("scope=%q target=%q ns=%q argv=%q", scope, target.ID, ns, argv)
					}
					return status
				},
			})
			args := []string{"-n", "team"}
			if name == "-demo" {
				args = append(args, "--")
			}
			args = append(args, name, "--")
			cmd.SetArgs(append(args, child...))
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			if err := cmd.Execute(); err != status || calls != 1 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
		})
	}
}

func TestRunRequiresSeparatorBeforeLookup(t *testing.T) {
	for _, args := range [][]string{{"demo", "program"}, {"demo", "--"}, {"demo", "--", ""}, {"--", "demo", "--", "program"}} {
		cmd := New(Options{})
		cmd.SetArgs(args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		if err := cmd.Execute(); err != cli.ErrSyntax {
			t.Fatalf("args=%q err=%v", args, err)
		}
	}
}
