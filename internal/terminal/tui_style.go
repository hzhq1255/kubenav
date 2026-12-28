package terminal

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

type tuiTheme struct{ plain bool }

var tuiColors = [...]tcell.Color{
	presentation.Focus: tcell.ColorTeal, presentation.Success: tcell.ColorGreen, presentation.Warning: tcell.ColorYellow, presentation.Failure: tcell.ColorRed,
}

func (theme tuiTheme) color(role presentation.Role) tcell.Color {
	if theme.plain || tuiColors[role] == 0 {
		return tcell.ColorDefault
	}
	return tuiColors[role]
}

// 值在这里统一净化和转义，布局仍按未加标签的文本度量。
func (theme tuiTheme) paint(text string, role presentation.Role) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = tview.Escape(presentation.Display(line))
	}
	text = strings.Join(lines, "\n")
	if role == presentation.Heading {
		return "[-:-:b]" + text + "[-:-:-]"
	}
	if color := theme.color(role); color != tcell.ColorDefault {
		return "[" + color.Name() + "]" + text + "[-]"
	}
	return text
}

func (theme tuiTheme) cursor(focused bool) string {
	if focused {
		return theme.paint("> ", presentation.Focus)
	}
	return "  "
}

func (u *terminalUI) label(key string) string {
	if key == "Search" {
		return u.backend.lang.Text("Search: ")
	}
	l := u.backend.lang
	return l.Text(key) + presentation.Bilingual(l, ": ", "：")
}

func tuiText() *tview.TextView {
	text := tview.NewTextView().SetDynamicColors(true).SetTextColor(tcell.ColorDefault).SetWrap(false)
	text.SetBackgroundColor(tcell.ColorDefault)
	return text
}

func tuiTable() *tview.Table {
	table := tview.NewTable().SetSelectable(true, false).SetSelectedStyle(tcell.StyleDefault.Bold(true))
	table.SetBackgroundColor(tcell.ColorDefault)
	return table
}

func tuiCell(text string) *tview.TableCell {
	return tview.NewTableCell(text).SetTextColor(tcell.ColorDefault).SetBackgroundColor(tcell.ColorDefault)
}

func orDash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func tuiWrap(text string, width int) []string {
	width = max(2, width)
	var lines []string
	for {
		line, rest := render.Split(text, width)
		lines = append(lines, line)
		if rest == "" {
			return lines
		}
		text = rest
	}
}

func tuiPack(items []string, width int) []string {
	var lines []string
	line := ""
	for _, item := range items {
		switch {
		case line == "":
			line = item
		case render.Width(line+"  ·  "+item) <= width:
			line += "  ·  " + item
		default:
			lines = append(lines, line)
			line = item
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

type tuiSection struct {
	title     string
	titleRole presentation.Role
	fields    []detailField
	notes     []presentation.Note
}

type tuiDocument []tuiSection

func tuiFields(title string, groups ...[]detailField) tuiDocument {
	doc := tuiDocument{{title: title, titleRole: presentation.Heading}}
	for _, group := range groups {
		if len(group) > 0 {
			doc = append(doc, tuiSection{fields: group})
		}
	}
	return doc
}

func (u *terminalUI) documentText(doc tuiDocument, width int) string {
	var lines []string
	add := func(text string, role presentation.Role, prefix, continuation string) {
		text = presentation.Display(text)
		for {
			line, rest := render.Split(text, max(2, width-render.Width(prefix)))
			lines = append(lines, prefix+u.theme.paint(line, role))
			if rest == "" {
				return
			}
			text, prefix = rest, continuation
		}
	}
	for _, section := range doc {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if section.title != "" {
			role := section.titleRole
			if role == presentation.Plain {
				role = presentation.Heading
			}
			add(section.title, role, "", presentation.Indent)
		}
		for _, f := range section.fields {
			label := u.label(f.label)
			if render.Width(label) > min(width/3, width-26) {
				add(strings.TrimSpace(label), presentation.Plain, presentation.Indent, presentation.Indent)
				add(orDash(f.value), f.role, presentation.Indent+presentation.Indent, presentation.Indent+presentation.Indent)
			} else {
				add(orDash(f.value), f.role, presentation.Indent+label, presentation.Indent+presentation.Indent)
			}
		}
		for _, note := range section.notes {
			add(note.Text, note.Role, presentation.Indent, presentation.Indent)
		}
	}
	return strings.Join(lines, "\n")
}
