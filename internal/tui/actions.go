package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func (u *terminalUI) repairSelected() {
	selected, ok := u.selected()
	if !ok {
		return
	}
	id := selected.ID
	u.runTask("Repair entry", func() (tuiOutcome, error) {
		l := u.backend.Lang
		// 目录画面可能过时；仅用所选 ID 重查，不用条目名称或旧行号。
		item, err := u.backend.Directory.Item(id)
		if err != nil {
			if errs.Primary(err) == environment.ErrEntryMissing {
				return tuiOutcome{reload: true}, err
			}
			return tuiOutcome{}, errs.Wrap(err, "cannot check the selected entry for repair")
		}
		if item.ConfigProblem == nil {
			result := tuiOutcome{notice: presentation.Note{Text: l.Text("Repair is only for damaged entries."), Role: presentation.Plain}}
			if selected.ConfigProblem != nil {
				result.reload = true
				result.focus = []string{id}
			}
			return result, nil
		}
		path, err := u.askRaw("Repair · local kubeconfig", l.Text("Use a trusted local file with the original context. Leave blank to cancel."))
		// 只检查是否留空，不改动文件名中有意义的空白。
		if err != nil || strings.TrimSpace(path) == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		var plan importing.RepairPlan
		err = u.cancellable(l.Text("Preparing repair preview…"), func(ctx context.Context) error {
			var err error
			plan, err = u.backend.Repairer.PlanRepair(ctx, id, path)
			return err
		})
		if err != nil {
			return tuiOutcome{}, interaction.RepairPreviewError(err)
		}
		preview := plan.Preview()
		doc := tuiDocument{{fields: interaction.RepairFields(l, preview)}}
		for _, note := range interaction.RepairNotes(preview) {
			doc[0].notes = append(doc[0].notes, presentation.Note{Text: l.Text(note), Role: presentation.Warning})
		}
		if err := u.confirm("Repair preview", doc, interaction.RepairQuestion, "Repair", l.Text(interaction.RepairRescueWarning)); err != nil {
			return tuiOutcome{}, err
		}
		if err := plan.Commit(); err != nil {
			return tuiOutcome{reload: true, focus: []string{id}}, interaction.RepairCommitError(err)
		}
		return tuiOutcome{notice: u.resultNote("Repaired entry", preview.Name, presentation.Success), reload: true, focus: []string{preview.ID}}, nil
	})
}

func cancelledIfEmpty(err error) error {
	if err == nil {
		return interaction.ErrCancelled
	}
	return err
}

func (u *terminalUI) resultNote(label, value string, role presentation.Role) presentation.Note {
	return presentation.Note{Text: u.label(label) + value, Role: role}
}

func (u *terminalUI) currentContext() {
	u.runTask("Current context", func() (tuiOutcome, error) {
		env := os.Getenv("KUBECONFIG")
		active, err := u.backend.Environment.Current(env)
		if err != nil {
			return tuiOutcome{}, err
		}
		_, groups := interaction.CurrentDetailFields(u.backend.Lang, active, active.GlobalID(), env != "")
		title := interaction.CurrentHeading(u.backend.Lang, active, env != "")
		return tuiOutcome{doc: u.detailDocument(title, interaction.CurrentSections(), groups)}, nil
	})
}

func (u *terminalUI) backup() {
	u.runTask("Backup", func() (tuiOutcome, error) {
		l := u.backend.Lang
		path, err := u.ask("Backup output path", l.Text("Required. Leave blank to cancel."))
		if err != nil || path == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		u.writing()
		target, err := u.backend.Transfer.Backup(path)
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
		l := u.backend.Lang
		original, err := u.backend.Directory.Item(item.ID)
		if err != nil {
			return tuiOutcome{}, err
		}
		entries, err := u.backend.Directory.Entries()
		if err != nil {
			return tuiOutcome{}, err
		}
		var values interaction.Suggestions
		for _, entry := range entries {
			values.Add(entry.Metadata())
		}
		metadata := original.Metadata()
		if err := u.editMetadata(original.Context, &metadata, values, interaction.ImportProgress{}); err != nil {
			return tuiOutcome{}, err
		}
		updated := original.Entry
		updated.SetMetadata(metadata)
		changed := !original.SameMetadata(updated)
		fields := []interaction.DetailField{interaction.Field("ID", item.ID)}
		if changed {
			fields = append(fields, interaction.MetadataChanges(l, "—", original.Metadata(), metadata)...)
		} else {
			fields = append(fields, interaction.Field("Changes", l.Text("None")))
		}
		doc := tuiDocument{{title: original.Name, fields: fields}}
		if err := u.confirm("Edit preview", doc, "Save this entry's management info?", "Save", ""); err != nil {
			return tuiOutcome{}, err
		}
		if err := u.backend.Directory.Edit(original.Entry, metadata); err != nil {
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
	if u.backend.Local {
		task, label = "Session switch", "Switched session"
	}
	restored := u.restoredAt
	u.runTask(task, func() (tuiOutcome, error) {
		// tmux 连续缩放会合并约 250ms 内的 PTY 尺寸通知。只在小窗口
		// 刚恢复时让事件循环接收下一次通知，并在准备写入前复核。
		time.Sleep(time.Until(restored.Add(300 * time.Millisecond)))
		// 即使任务开始时等待期已过，也要检查按键后到达的尺寸通知。
		var cancel bool
		u.screen.QueueUpdate(func() {
			cancel = u.belowMinimum() || u.restoredAt != restored
		})
		if cancel {
			return tuiOutcome{}, interaction.ErrCancelled
		}
		reselect := presentation.Note{Text: u.backend.Lang.Text("Check the catalog and select the target again."), Role: presentation.Warning}
		target := activation.ViewedTarget(item.ID, item.Name, item.ViewedDigest)
		adopted, err := u.backend.Environment.PrepareSwitch(target)
		if err != nil {
			return tuiOutcome{reload: true, doc: tuiDocument{{notes: []presentation.Note{reselect}}}}, err
		}
		u.writing()
		entry, err := u.backend.Environment.SwitchDefault(target)
		result := tuiOutcome{reload: true}
		var notes []presentation.Note
		if err == nil {
			result.notice = u.resultNote(label, entry.Name, presentation.Success)
			if warning := interaction.SwitchNotice(u.backend.Lang, u.backend.Local, u.backend.Directory, u.backend.Environment, entry.ID, entry.RelativeReferences); warning != "" {
				notes = append(notes, presentation.Note{Text: warning, Role: presentation.Warning})
			}
		} else if errors.Is(err, activation.ErrEntryMissing) {
			notes = append(notes, reselect)
		}
		if adopted {
			notes = append(notes, presentation.Note{Text: u.backend.Lang.Text("The managed file changed; its current contents were accepted."), Role: presentation.Warning})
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
			item, err := u.backend.Directory.Item(id)
			if err != nil {
				return tuiOutcome{}, interaction.ProbeTargetsError(err)
			}
			targets = []model.Entry{item.Entry}
		} else {
			targets, err = u.backend.Directory.Entries()
			if err != nil {
				return tuiOutcome{}, interaction.ProbeTargetsError(err)
			}
		}
		if len(targets) == 0 {
			return tuiOutcome{notice: presentation.Note{Text: u.backend.Lang.Text("No entries to probe. Press a to import."), Role: presentation.Plain}}, nil
		}
		var rows []interaction.ProbeRow
		err = u.cancellable(u.backend.Lang.Text("Probing API servers…"), func(ctx context.Context) error {
			rows, err = interaction.CollectProbes(ctx, u.backend.Observation, targets, interaction.DefaultProbeTimeout)
			return err
		})
		if err != nil && len(rows) == 0 {
			return tuiOutcome{}, err
		}
		doc := u.probeDocument(rows, len(targets))
		return tuiOutcome{doc: doc, reload: true}, nil
	})
}

func (u *terminalUI) probeDocument(rows []interaction.ProbeRow, total int) tuiDocument {
	l := u.backend.Lang
	names := make(map[string]int, len(rows))
	failures := 0
	for _, row := range rows {
		names[presentation.Display(row.Name)]++
		if row.Err != nil || probe.FailureReason(row.Result) != "" {
			failures++
		}
	}
	var notes []presentation.Note
	if len(rows) < total {
		notes = append(notes, presentation.Note{Text: l.Format("Probe cancelled. Showing %d of %d results.", len(rows), total), Role: presentation.Plain})
	}
	if failures > 0 {
		notes = append(notes, presentation.Note{Text: l.Format("%d checks did not succeed.", failures), Role: presentation.Failure})
	}
	var doc tuiDocument
	if len(notes) > 0 {
		doc = append(doc, tuiSection{notes: notes})
	}
	for _, row := range rows {
		r := row.Result
		status := interaction.ProbeStatusText(l, r.Status)
		if status == "" {
			status = l.Text("not checked")
		}
		locals := []interaction.DetailField{
			{Label: "Service", Value: status, Role: interaction.ServiceRole(r.Status)},
			interaction.Field("Kubernetes version", r.Version),
			interaction.ProbeIdentityField(l, r.Identity, true),
			interaction.Field("Review API attempts", interaction.ProbeReviewText(r.ReviewAttempts, false)),
		}
		if row.Err != nil {
			locals = append(locals, interaction.DetailField{Label: "Problem", Value: interaction.ErrorText(l, row.Err, "cannot probe this target"), Role: presentation.Failure})
		}
		if names[presentation.Display(row.Name)] > 1 {
			locals = append([]interaction.DetailField{interaction.Field("ID", row.ID)}, locals...)
		}
		doc = append(doc, tuiSection{title: orDash(row.Name), fields: locals})
	}
	return doc
}
