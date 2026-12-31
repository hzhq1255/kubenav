package selector

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func tint(color string) string {
	if presentation.PlainColors() {
		return ""
	}
	return "[" + color + "]"
}

func pickerTitle(title string, width int) string {
	prefix := "◆ KubeNav / "
	if render.Width(prefix+title) > width {
		prefix = ""
	}
	return tint(presentation.GroupColor) + "[::b]" + prefix + "[-]" + tview.Escape(title)
}

func pickerInfo(text string, width int) string {
	rest := width - render.Width(text) - 2
	line := tview.Escape(text)
	if rest < 7 {
		return line
	}
	return line + "  " + presentation.Rule(rest, func(color, part string) string { return tint(color) + part })
}

func (v *selectorView) scopeLine(info string, width int) string {
	left := tint(presentation.GroupColor) + "[::b]" + tview.Escape(info) + "[::-]"
	if v.defaultID == "" {
		return left
	}
	for _, i := range v.visible {
		row := v.rows[i]
		if row.ID != v.defaultID {
			continue
		}
		legend := v.lang.Text("* = global default")
		space := width - render.Width(info) - render.Width(legend) - 2
		if space < 0 {
			return tint(presentation.DefaultColor) + tview.Escape(legend)
		}
		left += "  " + tint(presentation.DefaultColor) + tview.Escape(legend)
		if space >= 12 {
			name := render.Clip(selectorValue(row.Name), space-4, false, "…")
			left += strings.Repeat(" ", space-render.Width(name)-2) + "* " + tview.Escape(name)
		}
		break
	}
	return left
}

func (v *selectorView) drawSearch(s tcell.Screen, x, y, width int, full bool) int {
	top, base := presentation.SearchEdges(width)
	if full {
		printSelectorCell(s, top, tint(presentation.RuleColor), x, y, width)
		printSelectorCell(s, base, tint(presentation.RuleColor), x, y+2, width)
		y++
	}
	printSelectorCell(s, "│ / ", tint(presentation.Accent)+"[::b]", x, y, 4)
	printSelectorCell(s, "│", tint(presentation.RuleColor), x+width-1, y, 1)
	if v.searching {
		hint := v.lang.Text("Ctrl-U Clear")
		end := width - render.Width(hint) - 2
		printSelectorCell(s, hint, tint(presentation.Muted), x+end, y, width-end)
		v.search.SetRect(x+4, y, end-5, 1)
		v.search.Draw(s)
	} else {
		s.HideCursor()
		printSelectorCell(s, v.lang.Text("Search names, groups and namespaces"), tint(presentation.Muted), x+4, y, width-6)
	}
	if full {
		return 3
	}
	return 1
}

func pickerKeys(text string) string {
	parts := strings.Split(text, "  ")
	for i, part := range parts {
		key, label, ok := strings.Cut(part, " ")
		if !ok {
			parts[i] = tview.Escape(part)
			continue
		}
		style := "[::b]"
		if !presentation.PlainColors() {
			style = "[" + presentation.RowText + ":" + presentation.RowBackground + ":b]"
		}
		parts[i] = style + tview.Escape(key) + "[-:-:-] " + tview.Escape(label)
	}
	return strings.Join(parts, "  ")
}

func drawQuery(s tcell.Screen, field *tview.InputField, label string, x, y, width int) {
	label = "╭ " + label
	printSelectorCell(s, label, tint(presentation.Accent), x, y, width)
	printSelectorCell(s, "╮", tint(presentation.Accent), x+width-1, y, 1)
	start := render.Width(label)
	field.SetRect(x+start, y, width-start-1, 1)
	field.Draw(s)
}

func focusBand(s tcell.Screen, x, y, width int) {
	if !presentation.PlainColors() {
		style := tcell.StyleDefault.Background(tcell.GetColor(presentation.RowBackground))
		for i := range width {
			s.SetContent(x+i, y, ' ', nil, style)
		}
	}
	printSelectorCell(s, "▌>", selectorStyle(presentation.Focus), x+1, y, 2)
}

func pickerValue(s tcell.Screen, shown, raw, style string, query []string, mode presentation.MatchMode, x, y, width int) {
	if len(query) == 0 {
		printSelectorCell(s, shown, style, x, y, width)
		return
	}
	text := presentation.Highlight(render.Clip(shown, width, false, "…"), raw, query, mode, func(part string, hit bool) string {
		tag := style
		if hit {
			if !presentation.PlainColors() {
				tag += "[" + presentation.MatchColor + ":" + presentation.RowBackground + "]"
			}
			tag += "[::bu]"
		}
		return "[::U][-:-:-]" + tag + tview.Escape(part)
	})
	printSelectorLine(s, text, x, y, width)
}
