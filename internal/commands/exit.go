package commands

import (
	"errors"
	"io"

	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// exitCode 将已本地化的错误写入诊断流，子进程状态直接返回。
func exitCode(stderr io.Writer, err error) int {
	if err == nil {
		return 0
	}
	var status process.Status
	if errors.As(err, &status) {
		return int(status)
	}
	u := view.New(stderr, locale.English)
	if errors.Is(err, interaction.ErrCancelled) {
		u.Write("kubenav: ", presentation.Indent, presentation.Display(err.Error()), presentation.Plain, u.Sized)
		return 2
	}
	lines := []string{err.Error()}
	var diagnostics probecmd.Diagnostics
	if errors.As(err, &diagnostics) {
		lines = diagnostics
	}
	for _, line := range lines {
		u.Write(u.Paint("kubenav:", presentation.Failure)+" ", presentation.Indent, presentation.Display(line), presentation.Plain, u.Sized)
	}
	return 1
}
