package terminal

import (
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) previewRepair(preview importing.RepairPreview) error {
	u, output := newPreviewUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Repair preview"))
	u.fields(presentation.Indent, interaction.RepairFields(a.lang, preview)...)
	for _, note := range interaction.RepairNotes(preview) {
		u.note(a.lang.Text(note), presentation.Warning)
	}
	u.note(a.lang.Text(interaction.RepairRescueWarning), presentation.Warning)
	return output.check()
}

func (a app) repairSaved(name string) error {
	return newCLIUI(a.out, a.lang).result("Repaired entry", name, presentation.Success)
}
