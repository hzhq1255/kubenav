package terminal

import (
	"bufio"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/storage"
	"golang.org/x/term"
)

func isTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func run(args []string, in io.Reader, out, stderr io.Writer) (err error) {
	if handled, err := offlineSchema(out, args); handled {
		return err
	}
	// 补全元数据不依赖配置库和语言偏好。
	if len(args) > 1 && args[0] == "__command_metadata" &&
		((len(args) == 2 && args[1] == "commands") || (len(args) == 3 && args[1] == "flags")) {
		writeCommandMetadata(out, (app{}).cobraRoot(), args[1:])
		return nil
	}
	if len(args) == 1 && args[0] == "path" {
		return path.WriteEffective(out)
	}
	home, configRoot, root, err := paths()
	if err != nil {
		return err
	}
	lang := locale.English
	if !shellDataCommand(args) && !(len(args) > 0 && args[0] == "path") {
		lang, err = loadLanguage(configRoot)
		if err != nil {
			return err
		}
	}
	defer func() { err = lang.Localize(err) }()

	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		helpRoot := (app{}).cobraRoot()
		writeCLIHelp(out, lang, helpRoot)
		return nil
	}
	store, err := storage.New(root)
	if err != nil {
		return err
	}
	store.MigrationBackup = backup.MigrationBackup
	a := newApp(home, store)
	a.out = out
	a.console = console{in: bufio.NewReader(in), out: stderr, lang: lang}
	a.terminal = isTerminal(in)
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
