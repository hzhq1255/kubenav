package backup

import (
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/spf13/cobra"
)

type Options struct {
	Exporter backup.Backup
	output.Output
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand("backup FILE", "Export a private, versioned library backup", func(args []string) error {
		if len(args) != 1 {
			return cli.ErrSyntax
		}
		path, err := o.Exporter.Backup(args[0])
		if err != nil {
			return err
		}
		o.Success("Private backup saved (unencrypted credentials)", path)
		return nil
	})
}
