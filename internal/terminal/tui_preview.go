package terminal

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/commands/transfer"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type tuiImportSources func(importconfig.ImportSource) ([]importconfig.Source, error)

func (f tuiImportSources) ImportSources(source importconfig.ImportSource) ([]importconfig.Source, error) {
	return f(source)
}

func (u *terminalUI) importSources() {
	u.runTask("Import", func() (tuiOutcome, error) {
		lang := u.backend.lang
		tr := lang.text
		index, err := interact(u, func(done func(int, error)) {
			u.setBusy("")
			u.pickDialog("Import source", []string{tr("Local kubeconfig file"), tr("Legacy ~/.kube/config-* files"), tr("SSH host")}, 0, done)
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		kind := [...]importconfig.SourceKind{importconfig.LocalFile, importconfig.LegacyFiles, importconfig.SSHHost}[index]
		remoteTitle := tuiCopy(lang, "SSH · Kubeconfig path", "SSH · kubeconfig 路径")
		title := "Local kubeconfig file"
		if kind == importconfig.SSHHost {
			title = "SSH host"
		}
		source, err := readImportSource(kind, lang, func(prompt string) (string, error) {
			if kind == importconfig.LocalFile {
				return interact(u, func(done func(string, error)) {
					u.inputDialog(title, tuiNote{strings.TrimSpace(prompt), uiPlain}, "", localPathCompleter, done)
				})
			}
			if title == remoteTitle {
				prompt = fmt.Sprintf(tuiCopy(lang, "Remote kubeconfig path (empty uses %s).", "远端 kubeconfig 路径（留空使用 %s）。"), importconfig.DefaultRemotePath)
			}
			text, err := u.ask(title, strings.TrimSpace(prompt))
			title = remoteTitle
			return text, err
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		importer := u.backend.importer
		var draft importconfig.ImportDraft
		var problems []importconfig.ImportProblem
		var labels []string
		read := func(ctx context.Context, reader importconfig.Importer) error {
			sources := tuiImportSources(func(source importconfig.ImportSource) ([]importconfig.Source, error) {
				values, err := reader.ImportSources(source)
				for _, value := range values {
					labels = append(labels, value.Label())
				}
				return values, err
			})
			var err error
			draft, problems, err = collectImport(ctx, sources, source, catalog.Metadata{}, importSelection{
				choose: func(source string, contexts []importconfig.SourceContext) ([]string, error) {
					return interactContext(ctx, u, func(done func([]string, error)) {
						reading := u.busyNotice.text
						u.setBusy("")
						u.contextDialog(source, contexts, func(selected []string, err error) {
							if err == nil {
								u.setBusy(reading)
							}
							done(selected, err)
						})
					})
				},
			})
			return err
		}
		if source.Kind == importconfig.SSHHost {
			err = u.cancellable(tuiCopy(lang, "Reading SSH source…", "正在读取 SSH 来源…"), func(ctx context.Context) error {
				return u.readSource(ctx, source.Kind, read)
			})
		} else {
			u.screen.QueueUpdateDraw(func() { u.setBusy(tuiCopy(lang, "Reading…", "正在读取…")) })
			err = read(context.Background(), importer)
		}
		if err != nil {
			return tuiOutcome{}, err
		}
		plan, existing, err := importer.PlanImport(draft, false)
		if err != nil {
			return tuiOutcome{}, err
		}
		if err := editImport(plan, existing, u.editMetadata); err != nil {
			return tuiOutcome{}, err
		}
		return u.confirmImport("Import preview", source, labels, plan, problems)
	})
}

func (u *terminalUI) refreshSource() {
	item, ok := u.selected()
	if !ok {
		return
	}
	const title = "Refresh preview"
	u.runTask(title, func() (tuiOutcome, error) {
		var plan importconfig.ImportPlan
		var problems []importconfig.ImportProblem
		err := u.cancellable(tuiCopy(u.backend.lang, "Reading source…", "正在读取来源…"), func(ctx context.Context) error {
			return u.readSource(ctx, importconfig.SourceKind(item.Source.Kind), func(ctx context.Context, reader importconfig.Importer) error {
				var err error
				plan, problems, err = reader.PlanRefresh(ctx, item.ID)
				return err
			})
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		source := importconfig.ImportSource{Kind: importconfig.SourceKind(item.Source.Kind), Locator: item.Source.Locator, Path: item.Source.Path}
		return u.confirmImport(title, source, nil, plan, problems)
	})
}

func importDocument(l language, source importconfig.ImportSource, items []importconfig.ImportItem, problems []importconfig.ImportProblem) tuiDocument {
	scope := tuiSection{fields: []detailField{field("Target", l.text("Active library"))}}
	if onlyRefreshItems(items) {
		source = importconfig.ImportSource{}
	}
	switch source.Kind {
	case importconfig.LocalFile:
		scope.fields = append(scope.fields, field("Source", source.Locator))
	case importconfig.LegacyFiles:
		scope.fields = append(scope.fields, field("Source", l.text("Legacy ~/.kube/config-* files")))
	case importconfig.SSHHost:
		path := source.Path
		if path == "" {
			path = importconfig.DefaultRemotePath
		}
		scope.fields = append(scope.fields, field("SSH host", source.Locator), field("Source path", path))
	}
	doc := tuiDocument{scope}
	for _, item := range items {
		section := tuiSection{title: l.text(importActions[item.Action]) + tuiCopy(l, ": ", "：") + item.Metadata.Name}
		if item.Action == catalog.ImportRefresh {
			fields, notes := refreshPreview(l, item)
			section.fields = fields
			for _, note := range notes {
				section.notes = append(section.notes, tuiNote{note, uiPlain})
			}
			doc = append(doc, section)
			continue
		}
		section.fields = []detailField{field("Context", item.Context), field("API Server", item.Server),
			field("Reason", l.text(importReasons[item.Reason]))}
		if item.ExistingID != "" {
			section.fields = append(section.fields, field("ID", item.ExistingID))
		}
		if item.Action == catalog.ImportAdd {
			for _, f := range []detailField{field("Group", item.Metadata.Group), field("Tags", strings.Join(item.Metadata.Tags, ", ")), field("Description", item.Metadata.Description)} {
				if f.value != "" {
					section.fields = append(section.fields, f)
				}
			}
			if item.ExistingServer {
				section.notes = append(section.notes, tuiNote{l.text("API Server also used by an existing entry"), uiWarning})
			}
		}
		if len(item.Dependencies) > 0 {
			section.fields = append(section.fields, field("Dependencies", l.dependencies(item.Dependencies)))
		}
		doc = append(doc, section)
	}
	for _, problem := range problems {
		section := tuiSection{title: l.text("Invalid"), titleRole: uiWarning,
			fields: []detailField{field("Source", problem.Source)}}
		if problem.Context != "" {
			section.fields = append(section.fields, field("Context", problem.Context))
		}
		section.fields = append(section.fields, field("Reason", l.localize(problem.Err).Error()))
		doc = append(doc, section)
	}
	return doc
}

func (u *terminalUI) confirmImport(title string, source importconfig.ImportSource, labels []string, plan importconfig.ImportPlan, problems []importconfig.ImportProblem) (tuiOutcome, error) {
	l := u.backend.lang
	items := plan.Items()
	doc := importDocument(l, source, items, problems)
	if !plan.HasChanges() {
		noChange := tuiNote{l.text("No changes to write."), uiPlain}
		result := tuiOutcome{doc: append(tuiDocument{{notes: []tuiNote{noChange}}}, doc...)}
		if len(problems) > 0 {
			return result, errors.New("no valid changes to import")
		}
		return result, nil
	}
	writeCount := 0
	for _, item := range items {
		if item.Action == catalog.ImportAdd || item.Action == catalog.ImportRefresh {
			writeCount++
		}
	}
	risk := ""
	if skipped := len(items) + len(problems) - writeCount; skipped > 0 {
		risk = fmt.Sprintf(tuiCopy(l, "%d to write; %d will not be written.", "将写入 %d 项；%d 项不写入。"), writeCount, skipped)
	}
	action := tuiCopy(l, "Write changes", "写入变更")
	if onlyRefreshItems(items) {
		action = "Refresh from source"
		if risk == "" && slices.ContainsFunc(items, func(item importconfig.ImportItem) bool { return item.Refresh.AffectsShared }) {
			risk = l.text("Direct references update; copies stay unchanged.")
		}
	}
	if err := u.confirm(title, doc, "Write the previewed changes?", action, risk); err != nil {
		return tuiOutcome{}, err
	}
	// 新增计划只返回数量。用提交前 ID 和预览字段定位唯一匹配项，
	// 不把跳过项或并发出现的不相关条目当成本次提交结果。
	var before []catalog.Entry
	var beforeErr error
	if len(labels) > 0 {
		before, beforeErr = u.backend.directory.Entries()
	}
	count, err := plan.Commit()
	if err != nil {
		return tuiOutcome{reload: true}, err
	}
	result := tuiOutcome{reload: true}
	result.focus = u.committedImportIDs(source.Kind, labels, items, before, beforeErr)
	if skipped := len(items) + len(problems) - count; skipped > 0 {
		note := fmt.Sprintf(tuiCopy(l, "Saved %d entries; %d not written.", "已保存 %d 个条目；%d 项未写入。"), count, skipped)
		result.doc = append(tuiDocument{{notes: []tuiNote{{note, uiWarning}}}}, doc...)
	} else {
		result.notice = tuiNote{strings.TrimSpace(fmt.Sprintf(l.text("Saved %d entries.\n"), count)), uiSuccess}
	}
	return result, nil
}

func (u *terminalUI) committedImportIDs(kind importconfig.SourceKind, labels []string, items []importconfig.ImportItem, before []catalog.Entry, beforeErr error) []string {
	var ids []string
	hasAdd := false
	for _, item := range items {
		if item.Action == catalog.ImportRefresh {
			ids = append(ids, item.ExistingID)
		}
		hasAdd = hasAdd || item.Action == catalog.ImportAdd
	}
	if !hasAdd || beforeErr != nil {
		return ids
	}
	fresh, err := u.backend.directory.Catalog()
	if err != nil {
		return ids
	}
	known := make(map[string]bool, len(before))
	for _, entry := range before {
		known[entry.ID] = true
	}
	if kind == importconfig.LegacyFiles {
		kind = importconfig.LocalFile
	}
	for _, item := range items {
		if item.Action != catalog.ImportAdd {
			continue
		}
		match := ""
		for _, entry := range fresh {
			if known[entry.ID] || entry.Context != item.Context || kube.ServerOrigin(entry.Server) != item.Server || entry.Source.Kind != string(kind) {
				continue
			}
			label := entry.Source.Locator
			if kind == importconfig.SSHHost {
				label += ":" + entry.Source.Path
			}
			if !slices.Contains(labels, label) {
				continue
			}
			preview := entry.Entry
			preview.SetMetadata(item.Metadata)
			if !entry.SameMetadata(preview) {
				continue
			}
			if match != "" {
				match = ""
				break
			}
			match = entry.ID
		}
		if match != "" {
			ids = append(ids, match)
		}
	}
	return ids
}

func removalDocument(l language, preview activation.RemovalPreview, allowed bool) tuiDocument {
	doc := tuiDocument{{title: preview.Entry.Name, fields: []detailField{
		field("ID", preview.Entry.ID), field("Config file", preview.Path), field("API Server", preview.Server),
	}}}
	if allowed {
		references := tuiSection{title: tuiCopy(l, "References", "引用"), notes: []tuiNote{{l.text("Global default: not referenced"), uiPlain}}}
		if preview.Copies > 0 {
			references.notes = append(references.notes, tuiNote{l.text("Active sessions will keep using their copies after deletion."), uiWarning})
		}
		for _, ref := range preview.References {
			label := "Referenced by this session's KUBECONFIG"
			if ref.Err != nil {
				label = "Could not check KUBECONFIG path"
			}
			references.fields = append(references.fields, detailField{label, ref.Path, uiWarning})
		}
		references.notes = append(references.notes, tuiNote{l.text("Other shells may still reference this config; they cannot be checked here."), uiWarning})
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
		l := u.backend.lang
		plan, err := u.backend.environment.PlanRemoval(item.ID, os.Getenv("KUBECONFIG"))
		if plan == nil {
			return tuiOutcome{}, err
		}
		preview := plan.Preview()
		doc := removalDocument(l, preview, err == nil)
		if err != nil {
			return tuiOutcome{doc: doc}, err
		}
		risk := tuiCopy(l, "Other shells cannot be checked.", "无法检查其他终端的引用。")
		if len(preview.References) > 0 {
			risk = tuiCopy(l, "This session has references or unchecked paths. Review before deleting.", "当前会话有引用或未检查的路径，请先核对。")
		}
		if err := u.confirm("Delete entry", doc, "Delete this entry and its credential file?", "Delete", risk); err != nil {
			return tuiOutcome{}, err
		}
		if err := plan.Commit(); err != nil {
			return tuiOutcome{reload: true}, err
		}
		return tuiOutcome{notice: u.resultNote("Deleted entry and credential file", preview.Entry.Name, uiSuccess), reload: true}, nil
	})
}

func restoreDocument(l language, preview transfer.RestorePreview) tuiDocument {
	fields := []detailField{field("Target library", preview.Target), field("Entries", fmt.Sprint(preview.Count))}
	for _, dependency := range slices.Sorted(maps.Keys(preview.Dependencies)) {
		fields = append(fields, field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	return tuiDocument{{fields: fields, notes: []tuiNote{{l.text("Probe results are historical. Global default and KUBECONFIG will not change."), uiPlain}}}}
}

func (u *terminalUI) restore() {
	u.runTask("Restore", func() (tuiOutcome, error) {
		l := u.backend.lang
		path, err := u.ask("Backup input path", tuiCopy(l, "Required. Leave blank to cancel.", "必填，留空取消。"))
		if err != nil || path == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		root, err := u.ask("Destination library (empty uses this library)", tuiCopy(l, "The target must be empty. Leave blank to use the active library.", "目标必须为空库。留空使用当前库。"))
		if err != nil {
			return tuiOutcome{}, err
		}
		target, err := u.backend.transfer.Restore(path, root, func(preview transfer.RestorePreview) error {
			return u.confirm("Restore preview", restoreDocument(l, preview), "Restore to this empty library?", "Restore", "")
		})
		if err != nil {
			if target != "" {
				return tuiOutcome{doc: tuiFields("", []detailField{field("Target library", target)})}, err
			}
			return tuiOutcome{}, err
		}
		return tuiOutcome{notice: u.resultNote("Restored library", target, uiSuccess), reload: true}, nil
	})
}
