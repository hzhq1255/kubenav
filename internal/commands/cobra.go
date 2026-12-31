package commands

import (
	"github.com/hzhq1255/kubenav/internal/cli/output"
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
	d := dispatcher{
		Root: a.cobraRoot, Out: a.out, Lang: a.lang,
		Shortcut: a.shortcut,
		Complete: func() error { return zsh.Complete(a.out, a.directory.Entries) },
	}
	return d.execute(args)
}

func (a app) shortcut(args []string) error {
	o := zsh.Options{
		Scope: a.runtime.Scope, Choose: a.picker().Target, ConfigPath: a.directory.ConfigPath,
		PrepareSwitch: a.environment.PrepareSwitch, Lang: a.lang, Out: a.out,
	}
	return o.Shortcut(args)
}

func (a app) cobraRoot() *cobra.Command {
	picker := a.picker()
	switchPicker := picker
	switchPicker.Switching = true
	chooseUse := switchPicker.GlobalTarget
	if a.local {
		chooseUse = switchPicker.Target
	}
	launch := a.launcher().Launch
	collector := importcmd.Collector{Menu: a.importMenu(), Input: a.stdin, Importer: a.importer}
	streams := output.New(a.out, a.console.Out, a.lang)
	root := newRoot(rootOptions{
		Use: use.Options{
			Runtime: a.runtime, Switcher: a.environment, Choose: chooseUse,
			Notice: a.switchNotice, Local: a.local, Output: streams,
		},
		NS: ns.Options{
			Runtime: a.runtime, Switcher: a.namespaces,
			Choose: picker.Namespace, Local: a.local, Output: streams,
		},
		TUI:     a.tuiOptions().Start,
		Shell:   shell.Options{Runtime: a.runtime, Choose: a.chooseShellTarget, Launch: launch},
		Run:     runcmd.Options{Exact: a.exact, Launch: launch, Output: streams},
		Path:    path.Options{Lookup: a.lookup, Directory: a.directory, Out: a.out},
		Current: current.Options{Reader: a.environment, Output: streams},
		Edit: edit.Options{
			Directory: a.directory, Choose: picker.WithTitle, Form: a.console.MetadataForm,
			Output: streams, Confirm: a.console.Confirm,
		},
		Remove: rm.Options{
			Choose: picker.Entry, Planner: a.environment,
			Output: streams, Confirm: a.console.Confirm,
		},
		Import: importcmd.Options{
			Planner: a.importer, Output: streams, Source: collector.Menu.Source,
			Collect: collector.Collect, Form: a.console.ImportForm, Confirm: a.console.ConfirmImport,
		},
		Probe: a.probeOptions(streams),
		Repair: repair.Options{
			Repairer: a.repairer, Output: streams,
			Confirm: a.console.Confirm,
		},
		Backup: backupcmd.Options{Exporter: a.transfer, Output: streams},
		Restore: restore.Options{
			Restorer: a.transfer, Output: streams,
			Confirm: a.console.Confirm,
		},
		List: ls.Options{
			Directory: a.directory, Defaults: a.environment, Output: streams,
		},
		Show: show.Options{
			Directory: a.directory, Defaults: a.environment, Output: streams,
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

func (a app) probeOptions(streams output.Output) probecmd.Options {
	return probecmd.Options{
		Directory: a.directory, Observation: a.observation, Output: streams,
		Choose: a.picker().From,
	}
}
