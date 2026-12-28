package terminal

import (
	"github.com/hzhq1255/kubenav/internal/cli"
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
	"github.com/hzhq1255/kubenav/internal/commands/zsh"
	"github.com/spf13/cobra"
)

func (a app) executeCobra(args []string) error {
	if len(args) > 0 && args[0] == "__kn_env" {
		o := zsh.Options{
			Scope: a.runtime.Scope, Choose: a.picker().Target, ConfigPath: a.directory.ConfigPath,
			PrepareSwitch: a.environment.PrepareSwitch, Lang: a.lang, Out: a.out,
		}
		return o.Shortcut(args[1:])
	}
	root := a.cobraRoot()
	if len(args) > 0 && args[0] == "__complete" {
		return zsh.Complete(a.out, a.directory.Entries)
	}
	if len(args) == 0 {
		args = []string{use.Name}
	}
	if commands.Find(root, args[0]) == nil {
		return cli.ErrSyntax
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) { commands.WriteCommandHelp(a.out, a.lang, cmd) })
	root.SetFlagErrorFunc(func(*cobra.Command, error) error { return cli.ErrSyntax })
	root.SetArgs(args)
	return root.Execute()
}

func (a app) cobraRoot() *cobra.Command {
	picker := a.picker()
	launch := a.launcher().Launch
	collector := importcmd.Collector{Menu: a.importMenu(), Input: a.stdin, Importer: a.importer}
	root := commands.NewRoot(commands.Options{
		Use: use.Options{
			Runtime: a.runtime, Switcher: a.environment, Choose: picker.Target,
			Notice: a.switchNotice, Local: a.local, Lang: a.lang, Out: a.out, ErrOut: a.console.Out,
		},
		NS: ns.Options{
			Runtime: a.runtime, Switcher: a.namespaces,
			Choose: picker.Namespace, Local: a.local, Lang: a.lang, Out: a.out,
		},
		TUI:     a.tui,
		Shell:   shell.Options{Runtime: a.runtime, Choose: a.chooseShellTarget, Launch: launch},
		Run:     runcmd.Options{Exact: a.exact, Launch: launch},
		Path:    path.Options{Lookup: a.lookup, Directory: a.directory, Out: a.out},
		Current: current.Options{Reader: a.environment, Out: a.out, Lang: a.lang},
		Edit: edit.Options{
			Directory: a.directory, Lang: a.lang, Choose: picker.WithTitle, Form: a.console.MetadataForm,
			Out: a.out, ErrOut: a.console.Out, Confirm: a.console.Confirm,
		},
		Remove: rm.Options{
			Lang: a.lang, Choose: picker.Entry, Planner: a.environment,
			Out: a.out, ErrOut: a.console.Out, Confirm: a.console.Confirm,
		},
		Import: importcmd.Options{
			Planner: a.importer, Lang: a.lang, Source: collector.Menu.Source,
			Collect: collector.Collect, Form: a.console.MetadataForm, Confirm: a.console.Confirm, ErrOut: a.console.Out,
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
			Exact: a.exact, Choose: picker.Entry,
		},
	})
	root.SetIn(a.console.In)
	root.SetOut(a.out)
	root.SetErr(a.console.Out)
	return root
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
		Choose: a.picker().From,
	}
}
