package terminal

import (
	"errors"
	"fmt"
	"os"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/tui"
)

func (a app) tui() error {
	hint := presentation.Bilingual(a.lang, "Use kubenav ls to browse entries or kubenav --help for commands.", "可用 kubenav ls 查看条目，或用 kubenav --help 查看命令。")
	// 全屏接管的是进程的终端，不是任意实现了 Fd 的 writer。
	if !a.terminal || !view.IsTerminal(a.out) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(a.console.Out, hint)
		return errors.New(a.lang.Text("tui requires an interactive terminal"))
	}
	return tui.Run(a.tuiBackend(), hint, console.RestoreSSHState)
}
