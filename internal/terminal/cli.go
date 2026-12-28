package terminal

import (
	"bufio"
	"io"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/internal/wiring"
)

func run(args []string, in io.Reader, out, stderr io.Writer) (err error) {
	if handled, err := commands.OfflineSchema(out, args); handled {
		return err
	}
	if commands.WriteMetadata(out, args) {
		return nil
	}
	if len(args) == 1 && args[0] == "path" {
		return path.WriteEffective(out)
	}
	home, configRoot, root, err := settings.ResolvePaths()
	if err != nil {
		return err
	}
	lang := locale.English
	if !commands.SkipLanguage(args) {
		lang, err = settings.LoadLanguage(configRoot)
		if err != nil {
			return err
		}
	}
	defer func() { err = lang.Localize(err) }()

	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		commands.WriteRootHelp(out, lang, commands.NewRoot(commands.Options{}))
		return nil
	}
	services, err := wiring.New(home, root)
	if err != nil {
		return err
	}
	a := bindApp(services)
	a.out = out
	a.console = console.Console{In: bufio.NewReader(in), Out: stderr, Lang: lang}
	a.terminal = view.IsTerminal(in)
	a.lang = lang
	a.stdin = in
	return a.executeCobra(args)
}

func bindApp(s wiring.Services) app {
	return app{
		runtime: s.Runtime, environment: s.Runtime, namespaces: s.Runtime,
		lookup: s.Lookup, local: s.Local, directory: s.Directory,
		importer: s.Importer, repairer: s.Repairer, observation: s.Observation, transfer: s.Transfer,
	}
}
