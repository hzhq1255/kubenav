package terminal

import (
	"errors"
	"fmt"
	"slices"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/managed"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
)

func (u *terminalUI) toggleChecked() {
	item, ok := u.selected()
	if !ok {
		return
	}
	if _, checked := u.checked[item.ID]; checked {
		delete(u.checked, item.ID)
	} else {
		original := item.Entry
		original.Tags = slices.Clone(original.Tags)
		u.checked[item.ID] = original
	}
	u.renderRows(nil)
}

func (u *terminalUI) checkedOutsideView() (hidden, missing int) {
	present, visible := 0, 0
	for _, item := range u.rows {
		if _, checked := u.checked[item.ID]; checked {
			present++
		}
	}
	for _, item := range u.visible {
		if _, checked := u.checked[item.ID]; checked {
			visible++
		}
	}
	return present - visible, len(u.checked) - present
}

func (u *terminalUI) editChecked() {
	tr := u.backend.lang.Text
	if len(u.checked) == 0 {
		u.notice = tuiNote{tr("No entries checked. Use Space in the catalog."), uiPlain}
		u.renderKeys()
		return
	}
	// 按完整目录的顺序取快照，不能跳过当前筛选条件之外的条目。
	originals := make([]catalog.Entry, 0, len(u.checked))
	for _, item := range u.rows {
		if original, checked := u.checked[item.ID]; checked {
			originals = append(originals, original)
		}
	}
	if len(originals) != len(u.checked) {
		u.notice = tuiNote{tr("Checked entries missing. Press X and check again."), uiWarning}
		u.renderKeys()
		return
	}
	hidden, _ := u.checkedOutsideView()
	u.batchEditForm(originals, func(changes []directory.MetadataChange, formErr error) {
		if errors.Is(formErr, errCancelled) {
			u.showCancelled()
			return
		}
		u.runTask("Batch edit", func() (tuiOutcome, error) {
			if formErr != nil {
				return tuiOutcome{}, formErr
			}
			doc, changed := batchEditDocument(u.backend.lang, changes, hidden)
			if changed == 0 {
				note := tuiNote{tr("No changes to management info."), uiPlain}
				return tuiOutcome{doc: append(tuiDocument{{notes: []tuiNote{note}}}, doc...)}, nil
			}
			question := fmt.Sprintf(tr("Save changes to %d of %d checked entries?"), changed, len(changes))
			if err := u.confirm("Batch edit preview", doc, question, "Save batch changes", ""); err != nil {
				return tuiOutcome{}, err
			}
			if err := u.backend.directory.EditBatch(changes); err != nil {
				result := tuiOutcome{reload: true}
				switch {
				case errors.Is(err, managed.ErrEntryMissing):
					err = managed.ErrEntryMissing
				case errors.Is(err, directory.ErrMetadataChanged):
					err = errors.New("Management info changed since the entries were checked.")
				default:
					return result, errors.New("Could not save changes. Check the library before retrying.")
				}
				result.doc = tuiDocument{{notes: []tuiNote{{tr("Press X in the catalog to clear checks, then check the entries again."), uiPlain}}}}
				return result, err
			}
			return tuiOutcome{reload: true, clearChecks: true,
				notice: tuiNote{fmt.Sprintf(tr("Entries updated: %d"), changed), uiSuccess}}, nil
		})
		u.setBusy("")
	})
}

// 在同一次按键处理内安装下一输入框。跨步骤无需等待后台任务，也不把按键重放到确认框。
func (u *terminalUI) batchEditForm(originals []catalog.Entry, done func([]directory.MetadataChange, error)) {
	tr := u.backend.lang.Text
	var edit directory.BatchEdit
	var askRemove func(string, tuiNote)
	askRemove = func(initial string, prompt tuiNote) {
		u.inputDialog("Remove tags", prompt, initial, nil, func(remove string, err error) {
			if err != nil {
				done(nil, err)
				return
			}
			edit.RemoveTags = parseTags(remove)
			changes, err := directory.PreviewBatch(originals, edit)
			if errors.Is(err, directory.ErrTagConflict) {
				// 仅回到冲突字段，保留其他字段和当前输入。
				askRemove(remove, tuiNote{u.backend.lang.Localize(err).Error(), uiFailure})
				return
			}
			done(changes, err)
		})
	}
	askAdd := func() {
		u.input("Add tags", tr("Separate tags with commas. Leave blank to add none."), "", func(add string, err error) {
			if err != nil {
				done(nil, err)
				return
			}
			edit.AddTags = parseTags(add)
			askRemove("", tuiNote{tr("Separate tags with commas. Leave blank to remove none."), uiPlain})
		})
	}
	var askGroup func()
	askGroup = func() {
		u.input("New group", tr("A group name is required. To clear, cancel and choose Clear group."), "", func(group string, err error) {
			if err != nil {
				done(nil, err)
				return
			}
			if group == "" {
				askGroup()
				return
			}
			edit.Group = &group
			askAdd()
		})
	}
	u.pickDialog("Batch edit · Group", []string{tr("Keep group"), tr("Set group"), tr("Clear group")}, 0, func(choice int, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		switch choice {
		case 1:
			askGroup()
		case 2:
			empty := ""
			edit.Group = &empty
			askAdd()
		default:
			askAdd()
		}
	})
}

func batchEditDocument(lang locale.Language, changes []directory.MetadataChange, hidden int) (tuiDocument, int) {
	var doc tuiDocument
	if hidden > 0 {
		note := fmt.Sprintf(lang.Text("Includes %d checked entries hidden by filters."), hidden)
		doc = append(doc, tuiSection{notes: []tuiNote{{note, uiPlain}}})
	}
	changed := 0
	for _, change := range changes {
		original := change.Original
		fields := []detailField{field("ID", original.ID), field("Context", original.Context)}
		updated := original
		updated.SetMetadata(change.Updated)
		if original.SameMetadata(updated) {
			fields = append(fields, field("Changes", lang.Text("None")))
		} else {
			changed++
			fields = append(fields, metadataChanges(lang, "—", original.Metadata(), change.Updated)...)
		}
		doc = append(doc, tuiSection{title: orDash(original.Name), fields: fields})
	}
	return doc, changed
}
