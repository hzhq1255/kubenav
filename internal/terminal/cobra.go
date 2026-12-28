package terminal

import (
	"fmt"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands"
	backupcmd "github.com/hzhq1255/kubenav/internal/commands/backup"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/edit"
	"github.com/hzhq1255/kubenav/internal/commands/import"
	"github.com/hzhq1255/kubenav/internal/commands/ls"
	"github.com/hzhq1255/kubenav/internal/commands/ns"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/repair"
	"github.com/hzhq1255/kubenav/internal/commands/restore"
	"github.com/hzhq1255/kubenav/internal/commands/rm"
	runcmd "github.com/hzhq1255/kubenav/internal/commands/run"
	"github.com/hzhq1255/kubenav/internal/commands/shell"
	"github.com/hzhq1255/kubenav/internal/commands/show"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func (a app) executeCobra(args []string) error {
	if len(args) > 0 && args[0] == "__kn_env" {
		return a.shortcutEnv(args[1:])
	}
	root := a.cobraRoot()
	if len(args) > 0 && args[0] == "__complete" {
		return a.completeCommand(args[1:])
	}
	if len(args) == 0 {
		args = []string{use.Name}
	}
	if commands.Find(root, args[0]) == nil {
		return cli.ErrSyntax
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) { writeCommandHelp(a.out, a.lang, cmd) })
	root.SetFlagErrorFunc(func(*cobra.Command, error) error { return cli.ErrSyntax })
	root.SetArgs(args)
	return root.Execute()
}

func (a app) cobraRoot() *cobra.Command {
	root := commands.NewRoot(commands.Options{
		Use: use.Options{
			Runtime: a.runtime, Switcher: a.environment, Choose: a.chooseTarget,
			Notice: a.switchNotice, Local: a.local, Lang: a.lang, Out: a.out, ErrOut: a.console.Out,
		},
		NS: ns.Options{
			Runtime: a.runtime, Switcher: a.namespaces,
			Choose: a.chooseNamespace, Local: a.local, Lang: a.lang, Out: a.out,
		},
		TUI:     a.tui,
		Shell:   shell.Options{Runtime: a.runtime, Choose: a.chooseShellTarget, Launch: a.launch},
		Run:     runcmd.Options{Exact: a.exact, Launch: a.launch},
		Path:    path.Options{Lookup: a.lookup, Directory: a.directory, Out: a.out},
		Current: current.Options{Reader: a.environment, Out: a.out, Lang: a.lang},
		Edit: edit.Options{
			Directory: a.directory, Lang: a.lang, Choose: a.chooseWithTitle, Form: a.console.MetadataForm,
			Out: a.out, ErrOut: a.console.Out, Confirm: a.console.Confirm,
		},
		Remove: rm.Options{
			Lang: a.lang, Choose: a.choose, Planner: a.environment,
			Out: a.out, ErrOut: a.console.Out, Confirm: a.console.Confirm,
		},
		Import: importcmd.Options{
			Planner: a.importer, Lang: a.lang, Source: a.importMenu().Source,
			Collect: a.collectCLIImport, Form: a.console.MetadataForm, Confirm: a.console.Confirm, ErrOut: a.console.Out,
		},
		Probe: a.probeOptions(),
		Repair: repair.Options{
			Repairer: a.repairer, Lang: a.lang, Out: a.out, ErrOut: a.console.Out,
			Confirm: a.console.Confirm,
		},
		Backup: backupcmd.Options{Exporter: a.transfer, Out: a.out, Lang: a.lang},
		Restore: restore.Options{
			Restorer: a.transfer, Lang: a.lang, Out: a.out, ErrOut: a.console.Out,
			Confirm: a.console.Confirm,
		},
		List: ls.Options{
			Directory: a.directory, Defaults: a.environment, Out: a.out, Lang: a.lang,
		},
		Show: show.Options{
			Directory: a.directory, Defaults: a.environment, Out: a.out, Lang: a.lang,
			Exact: a.exact, Choose: a.choose,
		},
	})
	root.SetIn(a.console.In)
	root.SetOut(a.out)
	root.SetErr(a.console.Out)
	for name, spec := range schemaCommands {
		commands.Find(root, name).Flags().Bool("schema", false, spec.help)
	}
	return root
}

func commandDescription(lang locale.Language, cmd *cobra.Command) string {
	description := lang.Text(cmd.Short)
	switch cmd.Name() {
	case use.Name:
		return description + lang.Text(". Try full ID, then name, then fuzzy search (including tags). Choose among multiple matches.")
	case "run", "path":
		return description + lang.Text(". Targets must be a full ID or a unique exact name (case-sensitive).")
	case "show", "probe":
		return description + lang.Text(". Fuzzy search is available except for JSON or YAML, which require a full ID or a unique exact name (case-sensitive).")
	}
	return description
}

func writeCommandHelp(out io.Writer, lang locale.Language, cmd *cobra.Command) {
	u := view.New(out, lang)
	u.Heading("kubenav " + cmd.Use)
	if cmd.Short != "" {
		u.Write(presentation.Indent, presentation.Indent, commandDescription(lang, cmd), presentation.Plain, true)
	}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		usage := lang.Text(f.Usage)
		if f.Name == "help" {
			usage = lang.Text("Show this help")
		}
		writeHelpLine(u, presentation.Indent, strings.Join(flagNames(f), ", "), usage)
	})
}

func writeCLIHelp(out io.Writer, lang locale.Language, root *cobra.Command) {
	t := lang.Text
	u := view.New(out, lang)
	u.Heading(t("KubeNav manages standalone Kubernetes contexts."))
	fmt.Fprintln(out)
	u.Heading(t("Common examples"))
	writeHelpLine(u, presentation.Indent, root.Name(), t("Search and switch the global default"))
	writeHelpLine(u, presentation.Indent, root.Name()+" shell dev", t("Start an isolated shell"))
	writeHelpLine(u, presentation.Indent, root.Name()+" current", t("Show what is active now"))
	fmt.Fprintln(out)
	for _, group := range []struct {
		title string
		names string
	}{
		{"Switch and inspect", "use shell run path current ns ls show"},
		{"Manage and verify entries", "import repair edit rm probe"},
		{"Library and terminal", "backup restore tui"},
	} {
		u.Heading(t(group.title))
		for _, name := range strings.Fields(group.names) {
			for _, cmd := range root.Commands() {
				if cmd.Name() == name && !cmd.Hidden {
					writeHelpLine(u, presentation.Indent, root.Name()+" "+cmd.Use, commandDescription(lang, cmd))
					cmd.Flags().VisitAll(func(f *pflag.Flag) {
						if !f.Hidden {
							writeHelpLine(u, presentation.Indent+presentation.Indent, strings.Join(flagNames(f), ", "), t(f.Usage))
						}
					})
					break
				}
			}
		}
		if group.title == "Library and terminal" {
			writeHelpLine(u, presentation.Indent, root.Name()+" --help", t("Show this help"))
		}
		fmt.Fprintln(out)
	}
	u.Heading(t("Settings"))
	u.Write(presentation.Indent, presentation.Indent, t(`Set "language" (zh-CN, en or auto) in ~/.config/kswitch/config.json (or $XDG_CONFIG_HOME/kswitch/config.json).`), presentation.Plain, true)
}

func writeHelpLine(u view.UI, indent, name, description string) {
	width := render.Width(indent + name)
	descriptionX := 38
	if u.Width < presentation.Wide {
		descriptionX = 32
	}
	if u.Width >= presentation.Narrow && width+2 <= descriptionX {
		prefix := indent + u.Paint(name, presentation.Focus) + strings.Repeat(" ", descriptionX-width)
		u.Write(prefix, strings.Repeat(" ", descriptionX), description, presentation.Plain, true)
		return
	}
	fmt.Fprintln(u.Out, indent+u.Paint(name, presentation.Focus))
	u.Write(indent+presentation.Indent, indent+presentation.Indent, description, presentation.Plain, true)
}

func flagNames(f *pflag.Flag) []string {
	names := []string{"--" + f.Name}
	if f.Shorthand != "" {
		names = append([]string{"-" + f.Shorthand}, names...)
	}
	return names
}

// 元数据独立于旧版 __complete 的条目 ID/名称协议，也不初始化配置库。
func writeCommandMetadata(out io.Writer, root *cobra.Command, args []string) {
	if len(args) == 1 {
		for _, cmd := range root.Commands() {
			fmt.Fprintln(out, cmd.Name())
		}
		return
	}
	for _, cmd := range root.Commands() {
		if cmd.Name() != args[1] {
			continue
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Hidden {
				return
			}
			for _, name := range flagNames(f) {
				fmt.Fprintln(out, name)
			}
		})
		return
	}
}

func (a app) importMenu() importcmd.Menu {
	return importcmd.Menu{
		Console: a.console,
		AskLocalPath: func(prompt string) (string, error) {
			return a.console.AskLocalImportPath(a.stdin, a.terminal, prompt)
		},
	}
}

func (a app) probeOptions() probecmd.Options {
	return probecmd.Options{
		Directory: a.directory, Observation: a.observation, Lang: a.lang, Out: a.out,
		Choose: a.chooseFrom,
	}
}
