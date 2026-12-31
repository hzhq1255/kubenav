package run

import (
	"bytes"
	"errors"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
)

type terminal struct{ bytes.Buffer }

func (*terminal) TerminalWidth() int { return 80 }

func TestExactHintOnlyForTerminal(t *testing.T) {
	t.Setenv("TERM", "xterm")
	for _, tty := range []bool{true, false} {
		var out terminal
		streams := output.New(nil, &out.Buffer, i18n.English)
		if tty {
			streams = output.New(nil, &out, i18n.English)
		}
		cmd := New(Options{Output: streams, Exact: func(q string) (string, error) { return environment.ExactID(nil, q) }})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		cmd.SetArgs([]string{"missing", "--", "true"})
		err := cmd.Execute()
		if err == nil || !errors.Is(err, environment.ErrNoMatch) || strings.Contains(err.Error(), "kubenav ls") != tty {
			t.Fatalf("%t: %v", tty, err)
		}
	}
}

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
