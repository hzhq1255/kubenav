package commands

import (
	"bufio"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	tuicmd "github.com/hzhq1255/kubenav/internal/commands/tui"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func (a app) switchNotice(id string, relative kube.RelativeReferences) string {
	return interaction.SwitchNotice(a.lang, a.local, a.directory, a.environment, id, relative)
}

func (a app) picker() selector.Picker {
	// 批量探测可以直接使用已有候选，只有实际选择时才需要目录和默认入口。
	directory, current := a.directory, a.environment
	return selector.Picker{
		Console: a.console, Terminal: a.terminal, Namespaces: a.namespaces,
		Catalog:   func() ([]environment.Item, error) { return directory.Catalog() },
		DefaultID: func() string { return current.DefaultID() },
	}
}

func (a app) exact(query string) (string, error) {
	entries, err := a.directory.Entries()
	if err != nil {
		return "", err
	}
	return environment.ExactID(entries, query)
}

func (a app) chooseShellTarget(query, title string) (activation.SwitchTarget, error) {
	a.console.In = bufio.NewReader(console.MenuInput{Reader: a.stdin})
	return a.picker().Target(query, title)
}

func (a app) launcher() process.Launcher {
	return process.Launcher{
		Runtime: a.runtime, In: a.stdin, Out: a.out, ErrOut: a.console.Out,
		Lang: a.lang, Terminal: a.terminal, Local: a.local,
	}
}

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
