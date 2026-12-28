package terminal

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) backupSaved(path string) {
	u := newCLIUI(a.out, a.lang)
	u.result("Private backup saved (unencrypted credentials)", path, presentation.Success)
}

func (a app) previewRestore(preview backup.RestorePreview) error {
	u, output := newPreviewUI(a.console.out, a.lang)
	writeCLIRestorePreview(u, preview)
	return output.check()
}

func (a app) libraryRestored(target string) {
	newCLIUI(a.out, a.lang).result("Restored library", target, presentation.Success)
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
