package tui

import (
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	screen "github.com/hzhq1255/kubenav/internal/tui"
	"github.com/spf13/cobra"
)

type Options struct {
	Backend     screen.Backend
	Terminal    bool
	Out, ErrOut io.Writer
}

func (o Options) Start() error {
	lang := o.Backend.Lang
	const hint = "Use kubenav ls to browse entries or kubenav --help for commands."
	// 全屏接管的是进程的终端，不是任意实现了 Fd 的 writer。
	if !o.Terminal || !view.IsTerminal(o.Out) || os.Getenv("TERM") == "dumb" {
		output.New(o.Out, o.ErrOut, lang).Message().Line(lang.Text(hint))
		return errs.New("tui requires an interactive terminal")
	}
	return screen.Run(o.Backend, hint, console.RestoreSSHState)
}

func New(start func() error) *cobra.Command {
	return cli.ExactCommand("tui", "Open the terminal library manager", func(args []string) error {
		if len(args) != 0 {
			return cli.ErrSyntax
		}
		return start()
	})
}
