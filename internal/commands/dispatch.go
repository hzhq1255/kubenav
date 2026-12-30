package commands

import (
	"io"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/errs"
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
	var helpErr error
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		if helpErr == nil {
			helpErr = writeCommandHelp(d.Out, d.Lang, cmd)
		}
	})
	root.SetFlagErrorFunc(func(*cobra.Command, error) error { return cli.ErrSyntax })
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		return err
	}
	return helpErr
}

// exitCode 先判定主状态，再逐条翻译。诊断流故障不覆盖主状态。
func exitCode(stderr io.Writer, lang locale.Language, err error) int {
	if _, help := err.(helpWriteError); err == nil || help {
		return 0
	}
	primary := errs.Primary(err)
	if status, ok := primary.(process.Status); ok {
		return int(status)
	}
	u := output.New(nil, stderr, lang).Message()
	if primary == interaction.ErrCancelled {
		u.Write("kubenav: ", presentation.Indent, lang.Text("cancelled"), presentation.Plain, u.Sized)
		return 2
	}
	for _, d := range errs.Diagnostics(interaction.PublicError(err, "operation failed")) {
		line := interaction.DiagnosticText(lang, d)
		u.Write(u.Paint("kubenav:", presentation.Failure)+" ", presentation.Indent, presentation.Display(line), presentation.Plain, u.Sized)
		if u.Err() != nil {
			break
		}
	}
	return 1
}
