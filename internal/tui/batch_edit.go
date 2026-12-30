package tui

import (
	"errors"
	"fmt"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"slices"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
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
	tr := u.backend.Lang.Text
	if len(u.checked) == 0 {
		u.notice = presentation.Note{Text: tr("No entries checked. Use Space in the catalog."), Role: presentation.Plain}
		u.renderKeys()
		return
	}
	// 按完整目录的顺序取快照，不能跳过当前筛选条件之外的条目。
	originals := make([]model.Entry, 0, len(u.checked))
	for _, item := range u.rows {
		if original, checked := u.checked[item.ID]; checked {
			originals = append(originals, original)
		}
	}
	if len(originals) != len(u.checked) {
		u.notice = presentation.Note{Text: tr("Checked entries missing. Press X and check again."), Role: presentation.Warning}
		u.renderKeys()
		return
	}
	hidden, _ := u.checkedOutsideView()
	u.batchEditForm(originals, func(changes []environment.MetadataChange, formErr error) {
		if interaction.Cancelled(formErr) {
			u.showCancelled()
			return
		}
		u.runTask("Batch edit", func() (tuiOutcome, error) {
			if formErr != nil {
				return tuiOutcome{}, formErr
			}
			doc, changed := batchEditDocument(u.backend.Lang, changes, hidden)
			if changed == 0 {
				note := presentation.Note{Text: tr("No changes to management info."), Role: presentation.Plain}
				return tuiOutcome{doc: append(tuiDocument{{notes: []presentation.Note{note}}}, doc...)}, nil
			}
			question := fmt.Sprintf(tr("Save changes to %d of %d checked entries?"), changed, len(changes))
			if err := u.confirm("Batch edit preview", doc, question, "Save batch changes", ""); err != nil {
				return tuiOutcome{}, err
			}
			if err := u.backend.Directory.EditBatch(changes); err != nil {
				result := tuiOutcome{reload: true}
				switch errs.Primary(err) {
				case environment.ErrEntryMissing:
					err = errs.Wrap(err, environment.ErrEntryMissing.Error())
				case environment.ErrMetadataChanged:
					err = errs.Wrap(err, "Management info changed since the entries were checked.")
				default:
					return result, errs.Wrap(err, "Could not save changes. Check the library before retrying.")
				}
				result.doc = tuiDocument{{notes: []presentation.Note{{Text: tr("Press X in the catalog to clear checks, then check the entries again."), Role: presentation.Plain}}}}
				return result, err
			}
			return tuiOutcome{reload: true, clearChecks: true,
				notice: presentation.Note{Text: fmt.Sprintf(tr("Entries updated: %d"), changed), Role: presentation.Success}}, nil
		})
		u.setBusy("")
	})
}

// 在同一次按键处理内安装下一输入框。跨步骤无需等待后台任务，也不把按键重放到确认框。
func (u *terminalUI) batchEditForm(originals []model.Entry, done func([]environment.MetadataChange, error)) {
	tr := u.backend.Lang.Text
	var edit environment.BatchEdit
	var askRemove func(string, presentation.Note)
	askRemove = func(initial string, prompt presentation.Note) {
		u.inputDialog("Remove tags", prompt, initial, nil, func(remove string, err error) {
			if err != nil {
				done(nil, err)
				return
			}
			edit.RemoveTags = interaction.ParseTags(remove)
			changes, err := environment.PreviewBatch(originals, edit)
			if errors.Is(err, environment.ErrTagConflict) {
				// 仅回到冲突字段，保留其他字段和当前输入。
				askRemove(remove, presentation.Note{Text: interaction.ErrorText(u.backend.Lang, err, "operation failed"), Role: presentation.Failure})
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
			edit.AddTags = interaction.ParseTags(add)
			askRemove("", presentation.Note{Text: tr("Separate tags with commas. Leave blank to remove none."), Role: presentation.Plain})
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

func batchEditDocument(lang locale.Language, changes []environment.MetadataChange, hidden int) (tuiDocument, int) {
	var doc tuiDocument
	if hidden > 0 {
		note := fmt.Sprintf(lang.Text("Includes %d checked entries hidden by filters."), hidden)
		doc = append(doc, tuiSection{notes: []presentation.Note{{Text: note, Role: presentation.Plain}}})
	}
	changed := 0
	for _, change := range changes {
		original := change.Original
		fields := []interaction.DetailField{interaction.Field("ID", original.ID), interaction.Field("Context", original.Context)}
		updated := original
		updated.SetMetadata(change.Updated)
		if original.SameMetadata(updated) {
			fields = append(fields, interaction.Field("Changes", lang.Text("None")))
		} else {
			changed++
			fields = append(fields, interaction.MetadataChanges(lang, "—", original.Metadata(), change.Updated)...)
		}
		doc = append(doc, tuiSection{title: orDash(original.Name), fields: fields})
	}
	return doc, changed
}
