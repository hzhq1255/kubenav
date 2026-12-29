package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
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
		remoteTitle := presentation.Bilingual(lang, "SSH · Kubeconfig path", "SSH · kubeconfig 路径")
		title := "Local kubeconfig file"
		if kind == importing.SSHHost {
			title = "SSH host"
		}
		source, err := interaction.ReadImportSource(kind, lang, func(prompt string) (string, error) {
			if kind == importing.LocalFile {
				return interact(u, func(done func(string, error)) {
					u.inputDialog(title, presentation.Note{Text: strings.TrimSpace(prompt), Role: presentation.Plain}, "", presentation.LocalPathCompleter(), done)
				})
			}
			if title == remoteTitle {
				prompt = fmt.Sprintf(presentation.Bilingual(lang, "Remote kubeconfig path (empty uses %s).", "远端 kubeconfig 路径（留空使用 %s）。"), importing.DefaultRemotePath)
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
			err = u.cancellable(presentation.Bilingual(lang, "Reading SSH source…", "正在读取 SSH 来源…"), func(ctx context.Context) error {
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
		if err := interaction.EditImport(plan, existing, u.editMetadata); err != nil {
			return tuiOutcome{}, err
		}
		return u.confirmImport("Import preview", source, plan, problems)
	})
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
		err := u.cancellable(presentation.Bilingual(u.backend.Lang, "Reading source…", "正在读取来源…"), func(ctx context.Context) error {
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

func importDocument(l locale.Language, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) tuiDocument {
	scope := tuiSection{fields: []interaction.DetailField{interaction.Field("Target", l.Text("Active library"))}}
	if interaction.OnlyRefreshItems(items) {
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
	for _, item := range items {
		section := tuiSection{title: l.Text(interaction.ImportActionLabel(item.Action)) + presentation.Bilingual(l, ": ", "：") + item.Metadata.Name}
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshPreview(l, item)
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
		section.fields = append(section.fields, interaction.Field("Reason", l.Localize(problem.Err).Error()))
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
			return result, errors.New("no valid changes to import")
		}
		return result, nil
	}
	writeCount := 0
	for _, item := range items {
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			writeCount++
		}
	}
	risk := ""
	if skipped := len(items) + len(problems) - writeCount; skipped > 0 {
		risk = fmt.Sprintf(presentation.Bilingual(l, "%d to write; %d will not be written.", "将写入 %d 项；%d 项不写入。"), writeCount, skipped)
	}
	action := presentation.Bilingual(l, "Write changes", "写入变更")
	if interaction.OnlyRefreshItems(items) {
		action = "Refresh from source"
		if risk == "" && slices.ContainsFunc(items, func(item importing.ImportItem) bool { return item.Refresh.AffectsShared }) {
			risk = l.Text("Direct references update; copies stay unchanged.")
		}
	}
	if err := u.confirm(title, doc, "Write the previewed changes?", action, risk); err != nil {
		return tuiOutcome{}, err
	}
	committed, err := plan.Commit()
	if err != nil {
		return tuiOutcome{reload: true}, err
	}
	result := tuiOutcome{reload: true, focus: committed.IDs}
	count := len(committed.IDs)
	if skipped := len(items) + len(problems) - count; skipped > 0 {
		note := fmt.Sprintf(presentation.Bilingual(l, "Saved %d entries; %d not written.", "已保存 %d 个条目；%d 项未写入。"), count, skipped)
		result.doc = append(tuiDocument{{notes: []presentation.Note{{Text: note, Role: presentation.Warning}}}}, doc...)
	} else {
		result.notice = presentation.Note{Text: strings.TrimSpace(fmt.Sprintf(l.Text("Saved %d entries.\n"), count)), Role: presentation.Success}
	}
	return result, nil
}

func removalDocument(l locale.Language, preview activation.RemovalPreview, allowed bool) tuiDocument {
	doc := tuiDocument{{title: preview.Entry.Name, fields: []interaction.DetailField{
		interaction.Field("ID", preview.Entry.ID), interaction.Field("Config file", preview.Path), interaction.Field("API Server", preview.Server),
	}}}
	if allowed {
		references := tuiSection{title: presentation.Bilingual(l, "References", "引用"), notes: []presentation.Note{{Text: l.Text("Global default: not referenced"), Role: presentation.Plain}}}
		if preview.Copies > 0 {
			references.notes = append(references.notes, presentation.Note{Text: l.Text("Active sessions will keep using their copies after deletion."), Role: presentation.Warning})
		}
		for _, ref := range preview.References {
			label := "Referenced by this session's KUBECONFIG"
			if ref.Err != nil {
				label = "Could not check KUBECONFIG path"
			}
			references.fields = append(references.fields, interaction.DetailField{Label: label, Value: ref.Path, Role: presentation.Warning})
		}
		references.notes = append(references.notes, presentation.Note{Text: l.Text("Other shells may still reference this config; they cannot be checked here."), Role: presentation.Warning})
		doc = append(doc, references)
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
		risk := presentation.Bilingual(l, "Other shells cannot be checked.", "无法检查其他终端的引用。")
		if len(preview.References) > 0 {
			risk = presentation.Bilingual(l, "This session has references or unchecked paths. Review before deleting.", "当前会话有引用或未检查的路径，请先核对。")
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

func restoreDocument(l locale.Language, preview backup.RestorePreview) tuiDocument {
	fields := []interaction.DetailField{interaction.Field("Target library", preview.Target), interaction.Field("Entries", fmt.Sprint(preview.Count))}
	for _, dependency := range slices.Sorted(maps.Keys(preview.Dependencies)) {
		fields = append(fields, interaction.Field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	return tuiDocument{{fields: fields, notes: []presentation.Note{{Text: l.Text("Probe results are historical. Global default and KUBECONFIG will not change."), Role: presentation.Plain}}}}
}

func (u *terminalUI) restore() {
	u.runTask("Restore", func() (tuiOutcome, error) {
		l := u.backend.Lang
		path, err := u.ask("Backup input path", presentation.Bilingual(l, "Required. Leave blank to cancel.", "必填，留空取消。"))
		if err != nil || path == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		root, err := u.ask("Destination library (empty uses this library)", presentation.Bilingual(l, "The target must be empty. Leave blank to use the active library.", "目标必须为空库。留空使用当前库。"))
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
