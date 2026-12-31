package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

// 菜单和多选共用光标列；默认标记、勾选和选择文字由各视图提供。
func (u *terminalUI) menu(count, selected int, line func(i, width int) string) (*tview.Table, func(int), func()) {
	table := tuiTable()
	width, previous := 0, -1
	update := func() {
		i, _ := table.GetSelection()
		if previous >= 0 && previous < count {
			table.GetCell(previous, 0).SetText(u.theme.cursor(false) + line(previous, width-2))
		}
		if i >= 0 && i < count {
			table.GetCell(i, 0).SetText(u.theme.cursor(true) + line(i, width-2))
		}
		previous = i
	}
	table.Select(selected, 0)
	table.SetSelectionChangedFunc(func(_, _ int) { update() })
	resize := func(w int) {
		if w == width {
			return
		}
		width = w
		for i := 0; i < count; i++ {
			table.SetCell(i, 0, tuiCell(u.theme.cursor(false)+line(i, width-2)))
		}
		update()
	}
	refresh := func() {
		w := width
		width = -1
		resize(w)
	}
	return table, resize, refresh
}

func (u *terminalUI) confirmDialog(title string, doc tuiDocument, question, action, risk string, done func(bool, error)) {
	l := u.backend.Lang
	body, resizeBody := u.document(doc)
	options := []string{l.Text("Cancel"), l.Text(action)}
	choices, resizeChoices, _ := u.menu(len(options), 0, func(i, width int) string {
		return u.theme.paint(render.Clip(options[i], width, false, "…"), presentation.Plain)
	})
	riskView, questionView := tuiText(), tuiText()
	review := reviewPrefix(doc)
	seen, required, lastWidth := 0, 0, 0
	prompt := question
	finish := func(accepted bool) {
		if accepted && len(review) > 0 && (lastWidth == 0 || seen < required) {
			// 跳到尚未显示的第一行，不能用 End 跳过中间的地址。
			_, _, _, height := body.GetRect()
			body.ScrollTo(max(0, seen-height/2), 0)
			choices.Select(0, 0)
			prompt = "Review API before confirming"
			return
		}
		u.closeDialog()
		if accepted && u.busy {
			u.setBusy(l.Text("Writing changes…"))
		}
		done(accepted, nil)
	}
	choices.SetSelectedFunc(func(row, _ int) { finish(row == 1) })
	hint := u.footer(l.Text("Enter Select · Esc Cancel  [y/N]\n↑↓ Choose · PgUp/PgDn Review"))
	layout := tuiDialogLayout().AddItem(riskView, 0, 0, false).AddItem(body, 0, 1, false).
		AddItem(questionView, 1, 0, false).AddItem(choices, 2, 0, true).AddItem(hint, 2, 0, false)
	u.dialog(title, layout, 20, func(w int) {
		resizeBody(w)
		if len(review) > 0 && lastWidth != w {
			lastWidth, seen = w, 0
			required = 1 + strings.Count(u.documentText(review, w), "\n")
			body.ScrollToBeginning()
		}
		resizeChoices(w)
		lines := presentation.Wrap(l.Text(prompt), w)
		questionView.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Heading))
		layout.ResizeItem(questionView, len(lines), 0)
		if risk != "" {
			lines := presentation.Wrap(risk, w)
			riskView.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Warning))
			layout.ResizeItem(riskView, len(lines), 0)
		}
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if seen < required {
			row, _ := body.GetScrollOffset()
			_, _, _, height := body.GetRect()
			if row <= seen {
				seen = max(seen, row+height)
			}
		}
		prompt = question
		switch event.Key() {
		case tcell.KeyEscape:
			finish(false)
			return nil
		case tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyHome, tcell.KeyEnd:
			body.InputHandler()(event, func(tview.Primitive) {})
			return nil
		case tcell.KeyRune:
			switch event.Rune() {
			case 'y':
				finish(true)
				return nil
			case 'n':
				finish(false)
				return nil
			}
		}
		return event
	})
}

func reviewPrefix(doc tuiDocument) tuiDocument {
	if len(doc) == 0 || doc[0].reviewFields == 0 {
		return nil
	}
	first := doc[0]
	first.fields = first.fields[:first.reviewFields]
	first.notes = nil
	return tuiDocument{first}
}

func (u *terminalUI) pickDialog(title string, labels []string, selected int, done func(int, error)) {
	choices, resize, _ := u.menu(len(labels), selected, func(i, width int) string {
		return u.theme.paint(render.Clip(presentation.Display(labels[i]), width, false, "…"), presentation.Plain)
	})
	choices.SetSelectedFunc(func(row, _ int) {
		u.closeDialog()
		done(row, nil)
	})
	hint := u.backend.Lang.Text("Enter Continue  ·  Esc Cancel  ·  ↑↓ Choose")
	footer := u.footer(hint)
	layout := tuiDialogLayout().AddItem(choices, 0, 1, true).AddItem(footer, 1, 0, false)
	u.dialog(title, layout, min(20, len(labels)+4), func(w int) {
		resize(w)
		lines := presentation.Wrap(hint, w)
		footer.SetText(u.theme.footerKeys(strings.Join(lines, "\n")))
		layout.ResizeItem(footer, len(lines), 0)
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			u.closeDialog()
			done(0, interaction.ErrCancelled)
			return nil
		}
		return event
	})
}

func (u *terminalUI) contextDialog(source string, options []importing.SourceContext, done func([]string, error)) {
	l := u.backend.Lang
	checked := make([]bool, len(options))
	selected := 0
	for i, option := range options {
		checked[i] = option.Current
		if option.Current {
			selected = i
		}
	}
	table, resizeMenu, refresh := u.menu(len(options), selected, func(i, width int) string {
		option := options[i]
		check, current := "[ ]", " "
		if checked[i] {
			check = "[x]"
		}
		if option.Current {
			current = "*"
		}
		name := render.Clip(presentation.Display(option.Name), min(max(width/2, 20), width-6), false, "…")
		line := check + " " + current + " " + name
		detail, role := kube.ServerOrigin(option.Details.Server), presentation.Plain
		if option.Problem != nil {
			detail, role = interaction.ErrorText(l, option.Problem, "cannot read this source"), presentation.Warning
		}
		if w := width - render.Width(line) - 2; w >= 12 && detail != "" {
			return u.theme.paint(line+"  ", presentation.Plain) + u.theme.paint(render.Clip(presentation.Display(detail), w, role == presentation.Plain, "…"), role)
		}
		return u.theme.paint(line, presentation.Plain)
	})
	label, legend := tuiText(), tuiText()
	hint := l.Text("Enter Continue  ·  Esc Cancel\n↑↓ Move  ·  Space Toggle  ·  a All")
	footer := u.footer(hint)
	layout := tuiDialogLayout().AddItem(label, 1, 0, false).AddItem(legend, 1, 0, false).
		AddItem(table, 0, 1, true).AddItem(footer, 2, 0, false)
	u.dialog("Select contexts", layout, 18, func(w int) {
		resizeMenu(w)
		keys, mark := "F1 "+l.Text("Details"), l.Text("* = source current context")
		gap := "  "
		if render.Width(keys+gap+mark) > w {
			gap = "\n"
		}
		legend.SetText(u.theme.footerKeys(keys) + gap + u.theme.paint(mark, presentation.Plain))
		layout.ResizeItem(legend, 1+strings.Count(gap, "\n"), 0)
		prefix := u.label("Source")
		label.SetText(u.theme.paint(prefix+render.Clip(presentation.Display(source), w-render.Width(prefix), true, "…"), presentation.Plain))
	}, func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyF1:
			i, _ := table.GetSelection()
			if i >= 0 && i < len(options) {
				o := options[i]
				fields := []interaction.DetailField{interaction.Field("Context", o.Name), interaction.Field("Source", source)}
				if o.Problem != nil {
					fields = append(fields, interaction.DetailField{Label: "Problem", Value: interaction.ErrorText(l, o.Problem, "cannot read this source"), Role: presentation.Warning})
				} else {
					fields = append(fields, interaction.Field("API Server", kube.ServerOrigin(o.Details.Server)))
				}
				u.showDocument("Context details", tuiDocument{{fields: fields}}, true)
			}
			return nil
		case tcell.KeyEscape:
			u.closeDialog()
			done(nil, interaction.ErrCancelled)
			return nil
		case tcell.KeyEnter:
			var names []string
			for i, check := range checked {
				if check {
					names = append(names, options[i].Name)
				}
			}
			if len(names) == 0 {
				footer.SetText(u.theme.paint(l.Text("Select at least one context.\nSpace Toggle  ·  Esc Cancel"), presentation.Warning))
			} else {
				u.closeDialog()
				done(names, nil)
			}
			return nil
		case tcell.KeyRune:
			i, _ := table.GetSelection()
			switch event.Rune() {
			case ' ':
				if i >= 0 && i < len(checked) {
					checked[i] = !checked[i]
					refresh()
				}
			case 'a':
				for i := range checked {
					checked[i] = true
				}
				refresh()
			default:
				return event
			}
			footer.SetText(u.theme.footerKeys(hint))
			return nil
		}
		return event
	})
}
