package commands

import (
	"github.com/hzhq1255/kubenav/internal/cli/console"
	tuicmd "github.com/hzhq1255/kubenav/internal/commands/tui"
)

func (a app) tuiOptions() tuicmd.Options {
	o := tuicmd.Options{Terminal: a.terminal, Out: a.out, ErrOut: a.console.Out}
	b := &o.Backend
	b.Environment, b.Directory, b.Importer = a.environment, a.directory, a.importer
	b.Repairer, b.Observation, b.Transfer = a.repairer, a.observation, a.transfer
	b.Runtime, b.Lang, b.Local = a.runtime, a.lang, a.local
	// 交接时再检查前台进程组，启动时的终端状态可能已经变化。
	in, out := a.stdin, a.out
	b.CanAuthenticateSSH = func() bool { return console.CanAuthenticateSSH(in, out) }
	return o
}
