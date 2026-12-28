package restore

import (
	"flag"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/spf13/cobra"
)

type Options struct {
	Restorer backup.Restore
	Lang     locale.Language
	Preview  func(backup.RestorePreview) error
	Confirm  func(string) error
	Restored func(string)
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
			o.Restored(target)
			return nil
		}
	})
}

func (o Options) confirm(preview backup.RestorePreview) error {
	if err := o.Preview(preview); err != nil {
		return err
	}
	return o.Confirm(o.Lang.Text("Restore to this empty library?"))
}
