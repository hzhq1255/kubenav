package terminal

import (
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/tui"
)

func (a app) tuiBackend() tui.Backend {
	// 交接时再检查前台进程组，启动时的终端状态可能已经变化。
	in, out := a.stdin, a.out
	return tui.Backend{
		Environment: a.environment, Directory: a.directory, Importer: a.importer,
		Repairer: a.repairer, Observation: a.observation, Transfer: a.transfer,
		Runtime: a.runtime, Lang: a.lang, Local: a.local,
		CanAuthenticateSSH: func() bool { return console.CanAuthenticateSSH(in, out) },
	}
}
