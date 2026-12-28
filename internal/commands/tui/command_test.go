package tui

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
)

func TestTUIOnlyStartsWithoutArguments(t *testing.T) {
	failure := errors.New("screen failed")
	calls := 0
	for _, args := range [][]string{{"extra"}, {}} {
		cmd := New(func() error { calls++; return failure })
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)
		err := cmd.Execute()
		if len(args) > 0 {
			if err != cli.ErrSyntax || calls != 0 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
		} else if err != failure || calls != 1 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	}
}
