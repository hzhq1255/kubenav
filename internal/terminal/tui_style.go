package terminal

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
	"github.com/rivo/tview"
)

type tuiTheme struct{ plain bool }

var tuiColors = [...]tcell.Color{
	uiFocus: tcell.ColorTeal, uiSuccess: tcell.ColorGreen, uiWarning: tcell.ColorYellow, uiFailure: tcell.ColorRed,
}

func (theme tuiTheme) color(role uiRole) tcell.Color {
	if theme.plain || tuiColors[role] == 0 {
		return tcell.ColorDefault
	}
	return tuiColors[role]
}

// 值在这里统一净化和转义，布局仍按未加标签的文本度量。
func (theme tuiTheme) paint(text string, role uiRole) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = tview.Escape(display(line))
	}
	text = strings.Join(lines, "\n")
	if role == uiHeading {
		return "[-:-:b]" + text + "[-:-:-]"
	}
	if color := theme.color(role); color != tcell.ColorDefault {
		return "[" + color.Name() + "]" + text + "[-]"
	}
	return text
}

func (theme tuiTheme) cursor(focused bool) string {
	if focused {
		return theme.paint("> ", uiFocus)
	}
	return "  "
}

func tuiCopy(lang locale.Language, en, zh string) string {
	if lang == locale.SimplifiedChinese {
		return zh
	}
	return en
}

func (u *terminalUI) label(key string) string {
	if key == "Search" {
		return u.backend.lang.Text("Search: ")
	}
	l := u.backend.lang
	return l.Text(key) + tuiCopy(l, ": ", "：")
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

type tuiNote struct {
	text string
	role uiRole
}

type tuiSection struct {
	title     string
	titleRole uiRole
	fields    []detailField
	notes     []tuiNote
}

type tuiDocument []tuiSection

func tuiFields(title string, groups ...[]detailField) tuiDocument {
	doc := tuiDocument{{title: title, titleRole: uiHeading}}
	for _, group := range groups {
		if len(group) > 0 {
			doc = append(doc, tuiSection{fields: group})
		}
	}
	return doc
}

func (u *terminalUI) documentText(doc tuiDocument, width int) string {
	var lines []string
	add := func(text string, role uiRole, prefix, continuation string) {
		text = display(text)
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
			if role == uiPlain {
				role = uiHeading
			}
			add(section.title, role, "", uiIndent)
		}
		for _, f := range section.fields {
			label := u.label(f.label)
			if render.Width(label) > min(width/3, width-26) {
				add(strings.TrimSpace(label), uiPlain, uiIndent, uiIndent)
				add(orDash(f.value), f.role, uiIndent+uiIndent, uiIndent+uiIndent)
			} else {
				add(orDash(f.value), f.role, uiIndent+label, uiIndent+uiIndent)
			}
		}
		for _, note := range section.notes {
			add(note.text, note.role, uiIndent, uiIndent)
		}
	}
	return strings.Join(lines, "\n")
}
