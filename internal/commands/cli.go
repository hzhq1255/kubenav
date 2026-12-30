package commands

import (
	"bufio"
	"io"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/internal/wiring"
)

type app struct {
	console     console.Console
	out         io.Writer
	environment activation.Environment
	namespaces  activation.Namespace
	directory   environment.Directory
	importer    importing.Importer
	repairer    importing.Repairer
	observation probe.Observation
	transfer    backup.Transfer
	terminal    bool
	lang        locale.Language
	runtime     activation.Runtime
	lookup      path.Lookup
	local       bool
	stdin       io.Reader
}

// Execute 执行命令并将结果转换为 shell 退出码。
func Execute(args []string, in io.Reader, out, stderr io.Writer) int {
	lang, err := run(args, in, out, stderr)
	return exitCode(stderr, lang, err)
}

func run(args []string, in io.Reader, out, stderr io.Writer) (locale.Language, error) {
	lang := locale.English
	if handled, err := offlineSchema(out, args); handled {
		return lang, err
	}
	if writeMetadata(out, args) {
		return lang, nil
	}
	if len(args) == 1 && args[0] == "path" {
		return lang, path.WriteEffective(out)
	}
	home, configRoot, root, err := settings.ResolvePaths()
	if err != nil {
		return lang, err
	}
	if !skipLanguage(args) {
		lang, err = settings.LoadLanguage(configRoot)
		if err != nil {
			return lang, err
		}
	}

	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		return lang, writeRootHelp(out, lang, newRoot(rootOptions{}))
	}
	services, err := wiring.New(home, root)
	if err != nil {
		return lang, err
	}
	a := bindApp(services)
	a.out = out
	a.console = console.Console{In: bufio.NewReader(in), Out: stderr, Lang: lang}
	a.terminal = view.IsTerminal(in)
	a.lang = lang
	a.stdin = in
	return lang, a.executeCobra(args)
}

func bindApp(s wiring.Services) app {
	return app{
		runtime: s.Runtime, environment: s.Runtime, namespaces: s.Runtime,
		lookup: s.Lookup, local: s.Local, directory: s.Directory,
		importer: s.Importer, repairer: s.Repairer, observation: s.Observation, transfer: s.Transfer,
	}
}
