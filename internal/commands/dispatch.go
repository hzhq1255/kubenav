package commands

import (
	"io"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/spf13/cobra"
)

// SkipLanguage 按原始参数识别偏好加载例外，不能用分派后的参数替代。
func SkipLanguage(args []string) bool {
	if len(args) == 2 && args[0] == current.Name {
		return current.IsShellField(args[1])
	}
	return len(args) == 1 && args[0] == "__complete" || len(args) > 0 && args[0] == "path"
}

type Dispatcher struct {
	Root     func() *cobra.Command
	Shortcut func([]string) error
	Complete func() error
	Out      io.Writer
	Lang     locale.Language
}

func (d Dispatcher) Execute(args []string) error {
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
	if Find(root, args[0]) == nil {
		return cli.ErrSyntax
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) { WriteCommandHelp(d.Out, d.Lang, cmd) })
	root.SetFlagErrorFunc(func(*cobra.Command, error) error { return cli.ErrSyntax })
	root.SetArgs(args)
	return root.Execute()
}
