package commands

import (
	"github.com/hzhq1255/kubenav/internal/commands/backup"
	"github.com/hzhq1255/kubenav/internal/commands/current"
	"github.com/hzhq1255/kubenav/internal/commands/edit"
	"github.com/hzhq1255/kubenav/internal/commands/import"
	"github.com/hzhq1255/kubenav/internal/commands/ls"
	"github.com/hzhq1255/kubenav/internal/commands/ns"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/repair"
	"github.com/hzhq1255/kubenav/internal/commands/restore"
	"github.com/hzhq1255/kubenav/internal/commands/rm"
	runcmd "github.com/hzhq1255/kubenav/internal/commands/run"
	"github.com/hzhq1255/kubenav/internal/commands/shell"
	"github.com/hzhq1255/kubenav/internal/commands/show"
	"github.com/hzhq1255/kubenav/internal/commands/tui"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/spf13/cobra"
)

type rootOptions struct {
	List    ls.Options
	Show    show.Options
	Current current.Options
	Path    path.Options
	Edit    edit.Options
	Remove  rm.Options
	Backup  backup.Options
	Restore restore.Options
	Repair  repair.Options
	Import  importcmd.Options
	Probe   probe.Options
	Use     use.Options
	NS      ns.Options
	TUI     func() error
	Shell   shell.Options
	Run     runcmd.Options
}

// newRoot 也用于离线帮助、补全和 Schema。注册时不能访问配置库。
func newRoot(o rootOptions) *cobra.Command {
	root := &cobra.Command{
		Use:               "kubenav",
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(ls.New(o.List), show.New(o.Show), current.New(o.Current), path.New(o.Path))
	root.AddCommand(edit.New(o.Edit), rm.New(o.Remove))
	root.AddCommand(backup.New(o.Backup), restore.New(o.Restore))
	root.AddCommand(importcmd.New(o.Import), repair.New(o.Repair))
	root.AddCommand(probe.New(o.Probe))
	root.AddCommand(use.New(o.Use), ns.New(o.NS), tui.New(o.TUI))
	root.AddCommand(shell.New(o.Shell), runcmd.New(o.Run))
	for name, spec := range schemaCommands {
		find(root, name).Flags().Bool("schema", false, spec.help)
	}
	return root
}

func find(root *cobra.Command, name string) *cobra.Command {
	for _, cmd := range root.Commands() {
		if cmd.Name() == name && !cmd.Hidden {
			return cmd
		}
	}
	return nil
}
