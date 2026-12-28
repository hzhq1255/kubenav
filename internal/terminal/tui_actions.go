package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func cancelledIfEmpty(err error) error {
	if err == nil {
		return errCancelled
	}
	return err
}

func (u *terminalUI) resultNote(label, value string, role presentation.Role) presentation.Note {
	return presentation.Note{Text: u.label(label) + value, Role: role}
}

func (u *terminalUI) currentContext() {
	u.runTask("Current context", func() (tuiOutcome, error) {
		env := os.Getenv("KUBECONFIG")
		active, err := u.backend.environment.Current(env)
		if err != nil {
			return tuiOutcome{}, err
		}
		title, groups := currentDetailFields(u.backend.lang, active, active.GlobalID(), env != "")
		return tuiOutcome{doc: tuiFields(title, groups...)}, nil
	})
}

func (u *terminalUI) backup() {
	u.runTask("Backup", func() (tuiOutcome, error) {
		l := u.backend.lang
		path, err := u.ask("Backup output path", presentation.Bilingual(l, "Required. Leave blank to cancel.", "必填，留空取消。"))
		if err != nil || path == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		u.writing()
		target, err := u.backend.transfer.Backup(path)
		if err != nil {
			return tuiOutcome{}, err
		}
		return tuiOutcome{notice: u.resultNote("Private backup saved (unencrypted credentials)", target, presentation.Success)}, nil
	})
}

func (u *terminalUI) editSelected() {
	item, ok := u.selected()
	if !ok {
		return
	}
	u.runTask("Edit", func() (tuiOutcome, error) {
		l := u.backend.lang
		original, err := u.backend.directory.Item(item.ID)
		if err != nil {
			return tuiOutcome{}, err
		}
		entries, err := u.backend.directory.Entries()
		if err != nil {
			return tuiOutcome{}, err
		}
		var values suggestions
		for _, entry := range entries {
			values.add(entry.Metadata())
		}
		metadata := original.Metadata()
		if err := u.editMetadata(original.Context, &metadata, values); err != nil {
			return tuiOutcome{}, err
		}
		updated := original.Entry
		updated.SetMetadata(metadata)
		changed := !original.SameMetadata(updated)
		fields := []detailField{field("ID", item.ID)}
		if changed {
			fields = append(fields, metadataChanges(l, "—", original.Metadata(), metadata)...)
		} else {
			fields = append(fields, field("Changes", l.Text("None")))
		}
		doc := tuiDocument{{title: original.Name, fields: fields}}
		if err := u.confirm("Edit preview", doc, "Save this entry's management info?", presentation.Bilingual(l, "Save", "保存"), ""); err != nil {
			return tuiOutcome{}, err
		}
		if err := u.backend.directory.Edit(original.Entry, metadata); err != nil {
			return tuiOutcome{reload: true}, err
		}
		note := presentation.Note{Text: l.Text("No changes to management info."), Role: presentation.Plain}
		if changed {
			note = u.resultNote("Management info saved", metadata.Name, presentation.Success)
		}
		return tuiOutcome{notice: note, reload: true, focus: []string{item.ID}}, nil
	})
}

func (u *terminalUI) switchSelected() {
	item, ok := u.selected()
	if !ok {
		return
	}
	task, label := "Global switch", "Switched global default"
	if u.backend.local {
		task, label = "Session switch", "Switched session"
	}
	u.runTask(task, func() (tuiOutcome, error) {
		reselect := presentation.Note{Text: presentation.Bilingual(u.backend.lang, "Check the catalog and select the target again.", "请核对目录并重新选择目标。"), Role: presentation.Warning}
		target := activation.ViewedTarget(item.ID, item.Name, item.ViewedDigest)
		adopted, err := u.backend.environment.PrepareSwitch(target)
		if err != nil {
			return tuiOutcome{reload: true, doc: tuiDocument{{notes: []presentation.Note{reselect}}}}, err
		}
		u.writing()
		entry, err := u.backend.environment.SwitchDefault(target)
		result := tuiOutcome{reload: true}
		var notes []presentation.Note
		if err == nil {
			result.notice = u.resultNote(label, entry.Name, presentation.Success)
			if warning := switchNotice(u.backend.lang, u.backend.local, u.backend.directory, u.backend.environment, entry.ID, entry.RelativeReferences); warning != "" {
				notes = append(notes, presentation.Note{Text: warning, Role: presentation.Warning})
			}
		} else if errors.Is(err, activation.ErrEntryMissing) {
			notes = append(notes, reselect)
		}
		if adopted {
			notes = append(notes, presentation.Note{Text: presentation.Bilingual(u.backend.lang, "The managed file changed; its current contents were accepted.", "受管文件已变化，已接管文件的当前内容。"), Role: presentation.Warning})
		}
		if len(notes) > 0 {
			if err == nil {
				notes = append([]presentation.Note{result.notice}, notes...)
			}
			result.doc = tuiDocument{{notes: notes}}
		}
		return result, err
	})
}

func (u *terminalUI) probeSelected() {
	if item, ok := u.selected(); ok {
		u.probeTargets("Probe", item.ID)
	}
}

func (u *terminalUI) probeCatalog() {
	u.probeTargets("Probe all contexts", "")
}

func (u *terminalUI) probeTargets(title, id string) {
	u.runTask(title, func() (tuiOutcome, error) {
		var targets []model.Entry
		var err error
		if id != "" {
			// 与原单项入口一样按 ID 重新读取，而不是使用屏幕快照。
			item, err := u.backend.directory.Item(id)
			if err != nil {
				return tuiOutcome{}, errProbeTargets
			}
			targets = []model.Entry{item.Entry}
		} else {
			targets, err = u.backend.directory.Entries()
			if err != nil {
				return tuiOutcome{}, errProbeTargets
			}
		}
		if len(targets) == 0 {
			return tuiOutcome{notice: presentation.Note{Text: presentation.Bilingual(u.backend.lang, "No entries to probe. Press a to import.", "没有可探测的条目。按 a 导入。"), Role: presentation.Plain}}, nil
		}
		var rows []probeRow
		err = u.cancellable(presentation.Bilingual(u.backend.lang, "Probing API servers…", "正在探测 API 服务…"), func(ctx context.Context) error {
			rows, err = collectProbes(ctx, u.backend.lang, u.backend.observation, targets, defaultProbeTimeout)
			return err
		})
		if err != nil && len(rows) == 0 {
			return tuiOutcome{}, err
		}
		doc := u.probeDocument(rows, len(targets))
		return tuiOutcome{doc: doc, reload: true}, nil
	})
}

func (u *terminalUI) probeDocument(rows []probeRow, total int) tuiDocument {
	l := u.backend.lang
	names := make(map[string]int, len(rows))
	failures := 0
	for _, row := range rows {
		names[presentation.Display(row.name)]++
		if row.err != nil || probe.FailureReason(row.result) != "" {
			failures++
		}
	}
	var notes []presentation.Note
	if len(rows) < total {
		notes = append(notes, presentation.Note{Text: fmt.Sprintf(presentation.Bilingual(l, "Probe cancelled. Showing %d of %d results.", "探测已取消，显示 %d/%d 项结果。"), len(rows), total), Role: presentation.Plain})
	}
	if failures > 0 {
		notes = append(notes, presentation.Note{Text: fmt.Sprintf(presentation.Bilingual(l, "%d checks did not succeed.", "%d 项探测未成功。"), failures), Role: presentation.Failure})
	}
	var doc tuiDocument
	if len(notes) > 0 {
		doc = append(doc, tuiSection{notes: notes})
	}
	for _, row := range rows {
		r := row.result
		status := l.ProbeStatusText(r.Status)
		if status == "" {
			status = l.Text("not checked")
		}
		identity := l.Text(r.Identity)
		if r.Identity == kube.Authentication {
			identity = l.Text("identity authentication failed")
		}
		locals := []detailField{
			{"Service", status, serviceRole(r.Status)},
			field("Kubernetes version", r.Version),
			{"Identity check", identity, identityRole(r.Identity)},
			field("Review API attempts", probeReviewText(r.ReviewAttempts, false)),
		}
		if row.err != nil {
			locals = append(locals, detailField{"Problem", l.Localize(row.err).Error(), presentation.Failure})
		}
		if names[presentation.Display(row.name)] > 1 {
			locals = append([]detailField{field("ID", row.id)}, locals...)
		}
		doc = append(doc, tuiSection{title: orDash(row.name), fields: locals})
	}
	return doc
}
