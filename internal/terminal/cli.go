package terminal

import (
	"bufio"
	"io"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/internal/storage"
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
	if !shellDataCommand(args) && !(len(args) > 0 && args[0] == "path") {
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
	store, err := storage.New(root)
	if err != nil {
		return err
	}
	store.MigrationBackup = backup.MigrationBackup
	a := newApp(home, store)
	a.out = out
	a.console = console.Console{In: bufio.NewReader(in), Out: stderr, Lang: lang}
	a.terminal = view.IsTerminal(in)
	a.lang = lang
	a.stdin = in
	return a.executeCobra(args)
}

func shellDataCommand(args []string) bool {
	if len(args) == 2 && args[0] == current.Name {
		return current.IsShellField(args[1])
	}
	return len(args) == 1 && args[0] == "__complete"
}
