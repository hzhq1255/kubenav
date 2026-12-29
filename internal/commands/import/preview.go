package importcmd

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func writePreview(u view.UI, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) {
	tr := u.Lang.Text
	title := "Import preview"
	if interaction.OnlyRefreshItems(items) {
		title = "Refresh preview"
		source = importing.ImportSource{}
	}
	u.Heading(tr(title))
	u.Fields(presentation.Indent, interaction.Field("Target", tr("Active library")))
	switch source.Kind {
	case importing.LocalFile:
		u.Fields(presentation.Indent, interaction.Field("Local kubeconfig file", source.Locator))
	case importing.LegacyFiles:
		u.Note(tr("Legacy ~/.kube/config-* files"), presentation.Plain)
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		u.Fields(presentation.Indent, interaction.Field("SSH host", source.Locator), interaction.Field("Source path", path))
	}
	writeItem := func(item importing.ImportItem) {
		role := presentation.Plain
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			role = presentation.Focus
		}
		u.Result(interaction.ImportActionLabel(item.Action), item.Metadata.Name, role)
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshPreview(u.Lang, item)
			u.Fields(presentation.Indent, fields...)
			for _, note := range notes {
				u.Note(note, presentation.Plain)
			}
			return
		}
		reason := tr(interaction.ImportReasonLabel(item.Reason))
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fields := []interaction.DetailField{interaction.Field("Context", item.Context), interaction.Field("API Server", item.Server), interaction.Field("Reason", reason)}
		if item.Action == importing.ImportAdd {
			for _, f := range []interaction.DetailField{interaction.Field("Group", item.Metadata.Group), interaction.Field("Tags", strings.Join(item.Metadata.Tags, ", ")),
				interaction.Field("Description", item.Metadata.Description)} {
				if f.Value != "" {
					fields = append(fields, f)
				}
			}
		}
		if len(item.Dependencies) > 0 {
			fields = append(fields, interaction.Field("Dependencies", u.Lang.Dependencies(item.Dependencies)))
		}
		u.Fields(presentation.Indent, fields...)
		if item.Action == importing.ImportAdd && item.ExistingServer {
			u.Note(tr("API Server also used by an existing entry"), presentation.Warning)
		}
	}
	fmt.Fprintln(u.Out)
	for _, item := range items {
		writeItem(item)
	}
	for _, problem := range problems {
		u.Result("Invalid", problem.Source, presentation.Warning)
		var fields []interaction.DetailField
		if problem.Context != "" {
			fields = append(fields, interaction.Field("Context", problem.Context))
		}
		fields = append(fields, interaction.Field("Reason", u.Lang.Localize(problem.Err).Error()))
		u.Fields(presentation.Indent, fields...)
	}
}
