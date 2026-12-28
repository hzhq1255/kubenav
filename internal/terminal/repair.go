package terminal

import (
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) previewRepair(preview importing.RepairPreview) error {
	u, output := view.NewPreview(a.console.out, a.lang)
	u.Heading(a.lang.Text("Repair preview"))
	u.Fields(presentation.Indent, interaction.RepairFields(a.lang, preview)...)
	for _, note := range interaction.RepairNotes(preview) {
		u.Note(a.lang.Text(note), presentation.Warning)
	}
	u.Note(a.lang.Text(interaction.RepairRescueWarning), presentation.Warning)
	return output.Check()
}

func (a app) repairSaved(name string) error {
	return view.New(a.out, a.lang).Result("Repaired entry", name, presentation.Success)
}
