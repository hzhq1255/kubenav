package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func (u *terminalUI) metadataDialog(context string, original model.Metadata, values interaction.Suggestions, done func(model.Metadata, error)) {
	l := u.backend.Lang
	names := []string{"Name", "Group", "Tags (comma-separated)", "Description"}
	var fields []*tview.InputField
	for _, value := range []string{original.Name, original.Group, strings.Join(original.Tags, ", "), original.Description} {
		fields = append(fields, u.textField("", value))
	}
	addSuggestions(fields[1], values.Groups, false)
	addSuggestions(fields[2], values.Tags, true)
	hint := presentation.Bilingual(l, "Tab Next · Enter Continue · Esc Cancel", "Tab 下项 · Enter 继续 · Esc 取消")
	target, footer := tuiText(), u.footer(hint)
	layout := tuiDialogLayout().AddItem(target, 1, 0, false)
	for i, f := range fields {
		layout.AddItem(f, 1, 0, i == 0)
	}
	buttons := tuiText()
	layout.AddItem(buttons, 2, 0, false).AddItem(nil, 0, 1, false).AddItem(footer, 1, 0, false)
	current := 0
	move := func(i int) {
		current = (i + 6) % 6
		for j, f := range fields {
			label := "  "
			if j == current {
				label = "> "
			}
			f.SetLabel(tview.Escape(label + u.label(names[j])))
		}
		buttons.SetText(u.theme.cursor(current == 4) + u.theme.paint(l.Text("Continue"), presentation.Plain) + "\n" +
			u.theme.cursor(current == 5) + u.theme.paint(l.Text("Cancel"), presentation.Plain))
		if current < len(fields) {
			u.screen.SetFocus(fields[current])
		} else {
			u.screen.SetFocus(buttons)
		}
	}
	cancel := func() {
		u.closeDialog()
		done(original, interaction.ErrCancelled)
	}
	save := func() {
		meta := model.Metadata{
			Name: strings.TrimSpace(fields[0].GetText()), Group: strings.TrimSpace(fields[1].GetText()),
			Tags: interaction.ParseTags(fields[2].GetText()), Description: strings.TrimSpace(fields[3].GetText()),
		}
		if err := meta.Validate(); err != nil {
			footer.SetText(u.theme.paint(l.Text("A name is required."), presentation.Failure))
			move(0)
			return
		}
		u.closeDialog()
		done(meta, nil)
	}
	for i, f := range fields {
		f.SetDoneFunc(func(key tcell.Key) {
			switch key {
			case tcell.KeyEscape:
				cancel()
			case tcell.KeyTab, tcell.KeyEnter:
				move(i + 1)
			case tcell.KeyBacktab:
				move(i - 1)
			}
		})
	}
	u.dialog("Management info", layout, 12, func(w int) {
		prefix := u.label("Context")
		target.SetText(u.theme.paint(prefix+render.Clip(presentation.Display(context), w-render.Width(prefix), false, "…"), presentation.Plain))
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if current < len(fields) {
			return event
		}
		switch event.Key() {
		case tcell.KeyEscape:
			cancel()
		case tcell.KeyTab:
			move(current + 1)
		case tcell.KeyBacktab:
			move(current - 1)
		case tcell.KeyEnter:
			if current == 4 {
				save()
			} else {
				cancel()
			}
		default:
			return event
		}
		return nil
	})
	move(0)
}

func addSuggestions(f *tview.InputField, values []string, tags bool) {
	if len(values) == 0 {
		return
	}
	f.SetAutocompleteFunc(func(text string) []string {
		prefix, suffix := "", text
		if i := strings.LastIndex(text, ","); tags && i >= 0 {
			prefix, suffix = text[:i+1]+" ", strings.TrimLeft(text[i+1:], " ")
		}
		if suffix == "" {
			return nil
		}
		var options []string
		for _, value := range values {
			if presentation.Display(value) == value && !strings.EqualFold(value, suffix) && strings.HasPrefix(strings.ToLower(value), strings.ToLower(suffix)) {
				options = append(options, prefix+value)
			}
		}
		return options
	})
}
