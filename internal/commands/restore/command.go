package restore

import (
	"flag"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Restorer backup.Restore
	output.Output
	Confirm func(string) error
}

func New(o Options) *cobra.Command {
	return cli.FlagCommand("restore FILE", "Validate, preview and restore to an empty library", func(fs *flag.FlagSet) func([]string) error {
		root := fs.String("to", "", "Restore to this library instead of the active library")
		return func(args []string) error {
			if len(args) != 1 {
				return cli.ErrSyntax
			}
			target, err := o.Restorer.Restore(args[0], *root, o.confirm)
			if err != nil {
				return err
			}
			o.Success("Restored library", target)
			return nil
		}
	})
}

func (o Options) confirm(preview backup.RestorePreview) error {
	u := o.Message()
	u.ReportHeading(u.Lang.Text("Restore preview"))
	fields := interaction.RestoreFields(preview, u.Sized && !u.Dumb)
	u.Fields(presentation.Indent, fields...)
	u.Note(u.Lang.Text("Probe results are historical. Global default and KUBECONFIG will not change."), presentation.Plain)
	if err := u.CheckPreview(); err != nil {
		return err
	}
	return o.Confirm(o.Lang.Text("Restore to this empty library?"))
}
