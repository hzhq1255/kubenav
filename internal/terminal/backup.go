package terminal

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) backupSaved(path string) {
	u := view.New(a.out, a.lang)
	u.Result("Private backup saved (unencrypted credentials)", path, presentation.Success)
}

func (a app) previewRestore(preview backup.RestorePreview) error {
	u, output := view.NewPreview(a.console.out, a.lang)
	writeCLIRestorePreview(u, preview)
	return output.Check()
}

func (a app) libraryRestored(target string) {
	view.New(a.out, a.lang).Result("Restored library", target, presentation.Success)
}

func writeCLIRestorePreview(u view.UI, preview backup.RestorePreview) {
	u.Heading(u.Lang.Text("Restore preview"))
	fields := []interaction.DetailField{interaction.Field("Target library", preview.Target), interaction.Field("Entries", fmt.Sprint(preview.Count))}
	for _, dependency := range slices.SortedFunc(maps.Keys(preview.Dependencies), cmp.Compare[string]) {
		fields = append(fields, interaction.Field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	u.Fields(presentation.Indent, fields...)
	u.Note(u.Lang.Text("Probe results are historical. Global default and KUBECONFIG will not change."), presentation.Plain)
}

func writeRestorePreview(out io.Writer, lang locale.Language, preview backup.RestorePreview) {
	tr := lang.Text
	fmt.Fprintf(out, tr("Restore preview\nEntries: %d\nTarget: %s\n"), preview.Count, presentation.Display(preview.Target))
	for _, dependency := range slices.SortedFunc(maps.Keys(preview.Dependencies), cmp.Compare[string]) {
		fmt.Fprintf(out, "%s: %d\n", tr(dependency), preview.Dependencies[dependency])
	}
	fmt.Fprintln(out, tr("Probe results are historical. Global default and KUBECONFIG will not change."))
}
