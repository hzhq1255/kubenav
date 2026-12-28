package backup

import (
	"io"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Exporter backup.Backup
	Out      io.Writer
	Lang     locale.Language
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
		view.New(o.Out, o.Lang).Result("Private backup saved (unencrypted credentials)", path, presentation.Success)
		return nil
	})
}
