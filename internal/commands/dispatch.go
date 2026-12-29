package commands

import (
	"errors"
	"io"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

// skipLanguage 按原始参数识别偏好加载例外，不能用分派后的参数替代。
func skipLanguage(args []string) bool {
	if len(args) == 2 && args[0] == current.Name {
		return current.IsShellField(args[1])
	}
	return len(args) == 1 && args[0] == "__complete" || len(args) > 0 && args[0] == "path"
}

type dispatcher struct {
	Root     func() *cobra.Command
	Shortcut func([]string) error
	Complete func() error
	Out      io.Writer
	Lang     locale.Language
}

func (d dispatcher) execute(args []string) error {
	if len(args) > 0 && args[0] == "__kn_env" {
		return d.Shortcut(args[1:])
	}
	root := d.Root()
	if len(args) > 0 && args[0] == "__complete" {
		return d.Complete()
	}
	if len(args) == 0 {
		args = []string{use.Name}
	}
	if find(root, args[0]) == nil {
		return cli.ErrSyntax
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) { writeCommandHelp(d.Out, d.Lang, cmd) })
	root.SetFlagErrorFunc(func(*cobra.Command, error) error { return cli.ErrSyntax })
	root.SetArgs(args)
	return root.Execute()
}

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
