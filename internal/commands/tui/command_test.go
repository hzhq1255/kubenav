package tui

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	screen "github.com/hzhq1255/kubenav/internal/tui"
)

type wrappedOutput struct{ bytes.Buffer }

func (*wrappedOutput) Fd() uintptr { return os.Stdout.Fd() }

func TestStartRejectsWrappedOutput(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	var out wrappedOutput
	var diag bytes.Buffer
	o := Options{Backend: screen.Backend{Lang: locale.SimplifiedChinese}, Terminal: true, Out: &out, ErrOut: &diag}
	err := o.Start()
	if err == nil || interaction.ErrorText(o.Backend.Lang, err, "operation failed") != "TUI 需要在交互式终端中运行。" || out.Len() != 0 ||
		diag.String() != "可用 kubenav ls 查看条目，或用 kubenav --help 查看命令。\n" {
		t.Fatalf("包装输出不应启动全屏：%v %q %q", err, out.String(), diag.String())
	}
}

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
