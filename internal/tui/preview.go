package tui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
)

func (u *terminalUI) importSources() {
	u.runTask("Import", func() (tuiOutcome, error) {
		lang := u.backend.Lang
		tr := lang.Text
		index, err := interact(u, func(done func(int, error)) {
			u.pickDialog("Import source", []string{tr("Local kubeconfig file"), tr("Legacy ~/.kube/config-* files"), tr("SSH host")}, 0, done)
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		kind := [...]importing.SourceKind{importing.LocalFile, importing.LegacyFiles, importing.SSHHost}[index]
		remoteTitle := "SSH · Kubeconfig path"
		title := "Local kubeconfig file"
		if kind == importing.SSHHost {
			title = "SSH host"
		}
		source, err := interaction.ReadImportSource(kind, lang, func(prompt string) (string, error) {
			if kind == importing.LocalFile {
				return interact(u, func(done func(string, error)) {
					u.inputDialog(title, presentation.Note{Text: strings.TrimSpace(prompt), Role: presentation.Plain}, "", completion.LocalPathCompleter(), done)
				})
			}
			if title == remoteTitle {
				prompt = lang.Format("Remote kubeconfig path (empty uses %s).", importing.DefaultRemotePath)
			}
			text, err := u.ask(title, strings.TrimSpace(prompt))
			title = remoteTitle
			return text, err
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		importer := u.backend.Importer
		var draft importing.ImportDraft
		var problems []importing.ImportProblem
		read := func(ctx context.Context, reader importing.Importer) error {
			var err error
			draft, problems, err = interaction.CollectImport(ctx, reader, source, model.Metadata{}, interaction.ImportSelection{
				Choose: func(source string, contexts []importing.SourceContext) ([]string, error) {
					return interactContext(ctx, u, func(done func([]string, error)) {
						u.contextDialog(source, contexts, done)
					})
				},
			})
			return err
		}
		if source.Kind == importing.SSHHost {
			err = u.cancellable(lang.Text("Reading SSH source…"), func(ctx context.Context) error {
				return u.readSource(ctx, source.Kind, read)
			})
		} else {
			err = read(context.Background(), importer)
		}
		if err != nil {
			return tuiOutcome{}, err
		}
		plan, existing, err := importer.PlanImport(draft, false)
		if err != nil {
			return tuiOutcome{}, err
		}
		batch := false
		err = interaction.EditImport(plan, existing, func(name string, meta *model.Metadata, values interaction.Suggestions, progress interaction.ImportProgress) error {
			batch = progress.Total > 1
			return u.editMetadata(name, meta, values, progress)
		})
		if err != nil {
			if batch && interaction.Cancelled(err) {
				return u.batchImportCancelled(), nil
			}
			return tuiOutcome{}, err
		}
		return u.confirmImport("Import preview", source, plan, problems)
	})
}

func (u *terminalUI) batchImportCancelled() tuiOutcome {
	return tuiOutcome{notice: presentation.Note{Text: u.backend.Lang.Text("Batch cancelled. Nothing saved.")}}
}

func (u *terminalUI) refreshSource() {
	item, ok := u.selected()
	if !ok {
		return
	}
	const title = "Refresh preview"
	u.runTask(title, func() (tuiOutcome, error) {
		var plan importing.ImportPlan
		var problems []importing.ImportProblem
		err := u.cancellable(u.backend.Lang.Text("Reading source…"), func(ctx context.Context) error {
			return u.readSource(ctx, importing.SourceKind(item.Source.Kind), func(ctx context.Context, reader importing.Importer) error {
				var err error
				plan, problems, err = reader.PlanRefresh(ctx, item.ID)
				return err
			})
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		source := importing.ImportSource{Kind: importing.SourceKind(item.Source.Kind), Locator: item.Source.Locator, Path: item.Source.Path}
		return u.confirmImport(title, source, plan, problems)
	})
}

func importDocument(l i18n.Language, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) tuiDocument {
	scope := tuiSection{fields: []interaction.DetailField{interaction.Field("Target", l.Text("Active library"))}}
	refreshOnly := interaction.OnlyRefreshItems(items)
	if refreshOnly {
		source = importing.ImportSource{}
	}
	switch source.Kind {
	case importing.LocalFile:
		scope.fields = append(scope.fields, interaction.Field("Source", source.Locator))
	case importing.LegacyFiles:
		scope.fields = append(scope.fields, interaction.Field("Source", l.Text("Legacy ~/.kube/config-* files")))
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		scope.fields = append(scope.fields, interaction.Field("SSH host", source.Locator), interaction.Field("Source path", path))
	}
	doc := tuiDocument{scope}
	if refreshOnly {
		doc = nil
	}
	for _, item := range items {
		section := tuiSection{title: l.Text(interaction.ImportActionLabel(item.Action)) + l.Text(": ") + item.Metadata.Name}
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshChangesFirst(l, item)
			if len(doc) == 0 {
				section.reviewFields = 2
				fields = append(fields, scope.fields...)
			}
			section.fields = fields
			for _, note := range notes {
				section.notes = append(section.notes, presentation.Note{Text: note, Role: presentation.Plain})
			}
			doc = append(doc, section)
			continue
		}
		section.fields = []interaction.DetailField{interaction.Field("Context", item.Context), interaction.Field("API Server", item.Server),
			interaction.Field("Reason", l.Text(interaction.ImportReasonLabel(item.Reason)))}
		if item.ExistingID != "" {
			section.fields = append(section.fields, interaction.Field("ID", item.ExistingID))
		}
		if item.Action == importing.ImportAdd {
			for _, f := range []interaction.DetailField{interaction.Field("Group", item.Metadata.Group), interaction.Field("Tags", strings.Join(item.Metadata.Tags, ", ")), interaction.Field("Description", item.Metadata.Description)} {
				if f.Value != "" {
					section.fields = append(section.fields, f)
				}
			}
			if item.ExistingServer {
				section.notes = append(section.notes, presentation.Note{Text: l.Text("API Server also used by an existing entry"), Role: presentation.Warning})
			}
		}
		if len(item.Dependencies) > 0 {
			section.fields = append(section.fields, interaction.Field("Dependencies", l.Dependencies(item.Dependencies)))
		}
		doc = append(doc, section)
	}
	for _, problem := range problems {
		section := tuiSection{title: l.Text("Invalid"), titleRole: presentation.Warning,
			fields: []interaction.DetailField{interaction.Field("Source", problem.Source)}}
		if problem.Context != "" {
			section.fields = append(section.fields, interaction.Field("Context", problem.Context))
		}
		section.fields = append(section.fields, interaction.Field("Reason", interaction.ErrorText(l, problem.Err, "cannot read this source")))
		doc = append(doc, section)
	}
	return doc
}

func (u *terminalUI) confirmImport(title string, source importing.ImportSource, plan importing.ImportPlan, problems []importing.ImportProblem) (tuiOutcome, error) {
	l := u.backend.Lang
	items := plan.Items()
	doc := importDocument(l, source, items, problems)
	if !plan.HasChanges() {
		noChange := presentation.Note{Text: l.Text("No changes to write."), Role: presentation.Plain}
		result := tuiOutcome{doc: append(tuiDocument{{notes: []presentation.Note{noChange}}}, doc...)}
		if len(problems) > 0 {
			return result, errs.New("no valid changes to import")
		}
		return result, nil
	}
	writeCount := 0
	for _, item := range items {
		if item.Action.PlansWrite() {
			writeCount++
		}
	}
	risk := ""
	if skipped := len(items) + len(problems) - writeCount; skipped > 0 {
		risk = l.Format("%d to write; %d will not be written.", writeCount, skipped)
	}
	action := "Write changes"
	if interaction.OnlyRefreshItems(items) {
		action = "Refresh from source"
		if risk == "" && len(items) == 1 {
			risk = refreshRisk(l, items[0].Refresh)
		} else if risk == "" && slices.ContainsFunc(items, func(item importing.ImportItem) bool { return item.Refresh.AffectsShared }) {
			risk = l.Text("Direct references update; copies stay unchanged.")
		}
	}
	if err := u.confirm(title, doc, "Write the previewed changes?", action, risk); err != nil {
		if writeCount > 1 && interaction.Cancelled(err) {
			return u.batchImportCancelled(), nil
		}
		return tuiOutcome{}, err
	}
	committed, err := plan.Commit()
	if err != nil {
		return tuiOutcome{reload: true}, err
	}
	result := tuiOutcome{reload: true, focus: committed.IDs}
	count := len(committed.IDs)
	if skipped := len(items) + len(problems) - count; skipped > 0 {
		note := l.Format("Saved %d entries; %d not written.", count, skipped)
		result.doc = append(tuiDocument{{notes: []presentation.Note{{Text: note, Role: presentation.Warning}}}}, doc...)
	} else {
		result.notice = presentation.Note{Text: strings.TrimSpace(fmt.Sprintf(l.Text("Saved %d entries.\n"), count)), Role: presentation.Success}
	}
	return result, nil
}

func refreshRisk(l i18n.Language, diff importing.RefreshDiff) string {
	var parts []string
	switch {
	case diff.GlobalDefault:
		parts = append(parts, l.Text("Global default"))
	case diff.AffectsShared:
		parts = append(parts, l.Text("Shared entry"))
	}
	if diff.Before.Server != diff.After.Server {
		parts = append(parts, l.Text("API changed"))
	} else if diff.PathChanged {
		parts = append(parts, l.Text("API path changed"))
	}
	if diff.Before.Namespace != diff.After.Namespace || diff.Before.NamespaceImplicit != diff.After.NamespaceImplicit {
		parts = append(parts, l.Text("Namespace changed"))
	}
	return strings.Join(parts, " · ")
}

func removalDocument(l i18n.Language, preview activation.RemovalPreview, allowed bool) tuiDocument {
	doc := tuiDocument{{title: preview.Entry.Name, fields: []interaction.DetailField{
		interaction.Field("ID", preview.Entry.ID), interaction.Field("Config file", preview.Path), interaction.Field("API Server", preview.Server),
	}}}
	if allowed {
		refs := interaction.RemovalReferences(l, preview)
		doc = append(doc, tuiSection{
			title:  l.Text("References"),
			fields: refs.Paths,
			notes:  append(refs.Summary, refs.OtherShells),
		})
	}
	return doc
}

func (u *terminalUI) removeSelected() {
	item, ok := u.selected()
	if !ok {
		return
	}
	u.runTask("Delete entry", func() (tuiOutcome, error) {
		l := u.backend.Lang
		plan, err := u.backend.Environment.PlanRemoval(item.ID, os.Getenv("KUBECONFIG"))
		if plan == nil {
			return tuiOutcome{}, err
		}
		preview := plan.Preview()
		doc := removalDocument(l, preview, err == nil)
		if err != nil {
			return tuiOutcome{doc: doc}, err
		}
		risk := l.Text("Other shells cannot be checked.")
		if len(preview.References) > 0 {
			risk = l.Text("This session has references or unchecked paths. Review before deleting.")
		}
		if err := u.confirm("Delete entry", doc, "Delete this entry and its credential file?", "Delete", risk); err != nil {
			return tuiOutcome{}, err
		}
		if err := plan.Commit(); err != nil {
			return tuiOutcome{reload: true}, err
		}
		return tuiOutcome{notice: u.resultNote("Deleted entry and credential file", preview.Entry.Name, presentation.Success), reload: true}, nil
	})
}

func restoreDocument(l i18n.Language, preview backup.RestorePreview) tuiDocument {
	fields := interaction.RestoreFields(preview, true)
	return tuiDocument{{fields: fields, notes: []presentation.Note{{Text: l.Text("Probe results are historical. Global default and KUBECONFIG will not change."), Role: presentation.Plain}}}}
}

func (u *terminalUI) restore() {
	u.runTask("Restore", func() (tuiOutcome, error) {
		l := u.backend.Lang
		path, err := u.ask("Backup input path", l.Text("Required. Leave blank to cancel."))
		if err != nil || path == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		root, err := u.ask("Destination library (empty uses this library)", l.Text("The target must be empty. Leave blank to use the active library."))
		if err != nil {
			return tuiOutcome{}, err
		}
		confirmed := false
		target, err := u.backend.Transfer.Restore(path, root, func(preview backup.RestorePreview) error {
			err := u.confirm("Restore preview", restoreDocument(l, preview), "Restore to this empty library?", "Restore", "")
			confirmed = err == nil
			return err
		})
		if err != nil {
			result := tuiOutcome{reload: confirmed}
			if target != "" {
				result.doc = tuiFields("", []interaction.DetailField{interaction.Field("Target library", target)})
			}
			return result, err
		}
		return tuiOutcome{notice: u.resultNote("Restored library", target, presentation.Success), reload: true}, nil
	})
}
