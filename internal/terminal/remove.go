package terminal

import (
	"fmt"
	"io"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/rm"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) removalOptions() rm.Options {
	return rm.Options{
		Lang: a.lang, Choose: a.choose, Confirm: a.console.confirm,
		Planner: a.environment,
		Preview: func(preview activation.RemovalPreview, references bool) error {
			u, output := view.NewPreview(a.console.out, a.lang)
			writeCLIRemovalPreview(u, preview, references)
			return output.Check()
		},
		Deleted: func(name string) {
			view.New(a.out, a.lang).Result("Deleted entry and credential file", name, presentation.Success)
		},
	}
}

func writeCLIRemovalPreview(u view.UI, preview activation.RemovalPreview, includeReferences bool) {
	tr := u.Lang.Text
	u.Heading(tr("Delete entry"))
	u.Fields(presentation.Indent, interaction.Field("Name", preview.Entry.Name), interaction.Field("ID", preview.Entry.ID),
		interaction.Field("Config file", preview.Path), interaction.Field("API Server", preview.Server))
	if !includeReferences {
		return
	}
	u.Note(tr("Global default: not referenced"), presentation.Plain)
	if preview.Copies > 0 {
		u.Note(tr("Active sessions will keep using their copies after deletion."), presentation.Warning)
	}
	for _, ref := range preview.References {
		label := "Referenced by this session's KUBECONFIG"
		if ref.Err != nil {
			label = "Could not check KUBECONFIG path"
		}
		u.Fields(presentation.Indent, interaction.DetailField{Label: label, Value: ref.Path, Role: presentation.Warning})
	}
	u.Note(tr("Other shells may still reference this config; they cannot be checked here."), presentation.Warning)
}

func writeRemovalPreview(out io.Writer, lang locale.Language, preview activation.RemovalPreview, includeReferences bool) {
	tr := lang.Text
	fmt.Fprintf(out, tr("Delete %s (%s) | API Server: %s\nConfig: %s\n"),
		presentation.Display(preview.Entry.Name), preview.Entry.ID, presentation.Display(preview.Server), presentation.Display(preview.Path))
	if !includeReferences {
		return
	}
	fmt.Fprintln(out, tr("Global default: not referenced"))
	if preview.Copies > 0 {
		fmt.Fprintln(out, tr("Active sessions will keep using their copies after deletion."))
	}
	for _, ref := range preview.References {
		if ref.Err != nil {
			fmt.Fprintf(out, tr("Could not check KUBECONFIG path: %s\n"), presentation.Display(ref.Path))
		} else {
			fmt.Fprintf(out, tr("Current shell's KUBECONFIG references this entry via %s\n"), presentation.Display(ref.Path))
		}
	}
	fmt.Fprintln(out, tr("Other shells may still reference this config; they cannot be checked here."))
}
