package tui

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/presentation"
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
	hint := presentation.Bilingual(lang, "Use kubenav ls to browse entries or kubenav --help for commands.", "可用 kubenav ls 查看条目，或用 kubenav --help 查看命令。")
	// 全屏接管的是进程的终端，不是任意实现了 Fd 的 writer。
	if !o.Terminal || !view.IsTerminal(o.Out) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(o.ErrOut, hint)
		return errors.New(lang.Text("tui requires an interactive terminal"))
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
