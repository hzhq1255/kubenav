package restore

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Restorer backup.Restore
	Lang     locale.Language
	Out      io.Writer
	ErrOut   io.Writer
	Confirm  func(string) error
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
			view.New(o.Out, o.Lang).Result("Restored library", target, presentation.Success)
			return nil
		}
	})
}

func (o Options) confirm(preview backup.RestorePreview) error {
	u, output := view.NewPreview(o.ErrOut, o.Lang)
	u.Heading(u.Lang.Text("Restore preview"))
	fields := []interaction.DetailField{interaction.Field("Target library", preview.Target), interaction.Field("Entries", fmt.Sprint(preview.Count))}
	for _, dependency := range slices.SortedFunc(maps.Keys(preview.Dependencies), cmp.Compare[string]) {
		fields = append(fields, interaction.Field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	u.Fields(presentation.Indent, fields...)
	u.Note(u.Lang.Text("Probe results are historical. Global default and KUBECONFIG will not change."), presentation.Plain)
	if err := output.Check(); err != nil {
		return err
	}
	return o.Confirm(o.Lang.Text("Restore to this empty library?"))
}
