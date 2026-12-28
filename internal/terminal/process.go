package terminal

import (
	"bufio"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/environment"
)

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
