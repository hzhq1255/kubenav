package terminal

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) backup(path string) error {
	path, err := a.transfer.Backup(path)
	if err != nil {
		return err
	}
	u := newCLIUI(a.out, a.lang)
	u.result("Private backup saved (unencrypted credentials)", path, presentation.Success)
	return nil
}

func (a app) newRestoreCommand() *cobra.Command {
	return cli.FlagCommand("restore FILE", "Validate, preview and restore to an empty library", func(fs *flag.FlagSet) func([]string) error {
		root := fs.String("to", "", "Restore to this library instead of the active library")
		return func(args []string) error {
			if len(args) != 1 {
				return cli.ErrSyntax
			}
			return a.restoreTo(args[0], *root)
		}
	})
}

func (a app) restoreTo(path, root string) error {
	target, err := a.transfer.Restore(path, root, func(preview backup.RestorePreview) error {
		u, output := newPreviewUI(a.console.out, a.lang)
		writeCLIRestorePreview(u, preview)
		if err := output.check(); err != nil {
			return err
		}
		return a.console.confirm(a.lang.Text("Restore to this empty library?"))
	})
	if err != nil {
		return err
	}
	newCLIUI(a.out, a.lang).result("Restored library", target, presentation.Success)
	return nil
}

func writeCLIRestorePreview(u cliUI, preview backup.RestorePreview) {
	u.heading(u.lang.Text("Restore preview"))
	fields := []interaction.DetailField{interaction.Field("Target library", preview.Target), interaction.Field("Entries", fmt.Sprint(preview.Count))}
	for _, dependency := range slices.SortedFunc(maps.Keys(preview.Dependencies), cmp.Compare[string]) {
		fields = append(fields, interaction.Field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	u.fields(presentation.Indent, fields...)
	u.note(u.lang.Text("Probe results are historical. Global default and KUBECONFIG will not change."), presentation.Plain)
}

func writeRestorePreview(out io.Writer, lang locale.Language, preview backup.RestorePreview) {
	tr := lang.Text
	fmt.Fprintf(out, tr("Restore preview\nEntries: %d\nTarget: %s\n"), preview.Count, presentation.Display(preview.Target))
	for _, dependency := range slices.SortedFunc(maps.Keys(preview.Dependencies), cmp.Compare[string]) {
		fmt.Fprintf(out, "%s: %d\n", tr(dependency), preview.Dependencies[dependency])
	}
	fmt.Fprintln(out, tr("Probe results are historical. Global default and KUBECONFIG will not change."))
}

func (a app) newBackupCommand() *cobra.Command {
	return cli.ExactCommand("backup FILE", "Export a private, versioned library backup", func(args []string) error {
		if len(args) != 1 {
			return cli.ErrSyntax
		}
		return a.backup(args[0])
	})
}
