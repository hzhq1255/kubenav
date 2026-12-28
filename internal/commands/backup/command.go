package backup

import (
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/spf13/cobra"
)

type Options struct {
	Exporter backup.Backup
	Saved    func(string)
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
		o.Saved(path)
		return nil
	})
}
