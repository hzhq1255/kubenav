package selector

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func (v *selectorView) selectedFields() []interaction.DetailField {
	item := v.rows[v.visible[v.current]]
	return []interaction.DetailField{
		interaction.Field("Name", item.Name), interaction.Field("API Server", server(item)), interaction.Field("Context", item.Context),
		interaction.Field("Namespace", interaction.SelectorNamespace(item, v.lang)), interaction.Field("User", item.User),
		{Label: "Status", Value: status(item, v.lang), Role: presentation.Failure},
		interaction.Field("Group", item.Group), interaction.Field("Tags", strings.Join(item.Tags, ", ")),
	}
}

func (v *selectorView) fieldLine(f interaction.DetailField) string {
	tr := v.lang.Text
	return tr(f.Label) + tr(": ") + selectorValue(f.Value)
}

func (v *selectorView) drawSummary(screen tcell.Screen, x, y, width, height int) {
	tr := v.lang.Text
	item := v.rows[v.visible[v.current]]
	if height >= 3 {
		printSelectorCell(screen, strings.Repeat("─", width), tint(presentation.Muted), x, y, width)
		y++
	}
	hint := tr("Tab Full details")
	space := width - render.Width(hint) - 2
	namespace := interaction.SelectorNamespace(item, v.lang)
	title := selectorValue(item.Name) + "  /  " + selectorValue(namespace)
	separateNS := render.Width("◇ "+title) > space || strings.TrimSuffix(v.cells[v.current][0], v.nameSuffix[v.current]) != selectorValue(item.Name)
	if separateNS {
		title = tr("Name") + tr(": ") + selectorValue(item.Name)
	}
	printSelectorCell(screen, "◇ "+title, tint(presentation.Accent)+"[::b]", x, y, space)
	hintX := min(space+2, render.Width("◇ "+title)+4)
	printSelectorLine(screen, pickerKeys(hint), x+hintX, y, width-hintX)
	metaWidth := width - 2
	label := tr("API Server") + tr(": ")
	meta := label + render.Clip(selectorValue(server(item)), metaWidth-render.Width(label), true, "…")
	if separateNS && namespace != "" {
		if next := meta + "  ·  " + v.fieldLine(interaction.Field("Namespace", namespace)); render.Width(next) <= metaWidth {
			meta = next
		}
	}
	var history string
	if item.ConfigProblem == nil && item.Probe.Status != "" && item.Digest == item.ViewedDigest {
		text := tr("Last service check") + tr(": ") + tr(item.Status())
		n := render.Width(text)
		if render.Width(meta)+n+4 <= width {
			metaWidth -= n + 2
			history = text
		}
	}
	for _, field := range []interaction.DetailField{interaction.Field("Group", item.Group), interaction.Field("Context", item.Context), interaction.Field("User", item.User)} {
		if field.Value != "" {
			next := meta + "  ·  " + v.fieldLine(field)
			if render.Width(next) <= metaWidth {
				meta = next
			}
		}
	}
	printSelectorCell(screen, meta, tint(presentation.Muted), x+2, y+1, metaWidth)
	if history != "" {
		printSelectorCell(screen, history, tint(presentation.StatusColor(interaction.CatalogListStatusRole(item.Status()))), x+4+render.Width(meta), y+1, render.Width(history))
	}
}

func (v *selectorView) drawPanel(screen tcell.Screen, x, y, width, height int) {
	screen.HideCursor()
	tr := v.lang.Text
	// 先量内容再确定面板尺寸；长值使用可用宽度，短详情不铺满整个终端。
	var fields []presentation.Note
	add := func(text string, role presentation.Role) {
		fields = append(fields, presentation.Note{Text: text, Role: role})
	}
	title, footer := tr("Selected context"), tr("Tab Back")+"  "+tr("Esc Cancel")+"  "+tr("? Help")
	if v.panel == selectorHelp {
		title, footer = tr("Keyboard shortcuts"), tr("? Back")+"  "+tr("Esc Cancel")
		add(tr("Navigation"), presentation.Heading)
		add(tr("↑↓ / PgUp PgDn  Move or page"), presentation.Plain)
		add(tr("Home/End  First/last in the list"), presentation.Plain)
		add(v.enterLabel(), presentation.Plain)
		add(tr("Tab Full details"), presentation.Plain)
		add(tr("Search and filters"), presentation.Heading)
		add(tr("/ Search or type to filter"), presentation.Plain)
		add(tr("Ctrl-U Clear and return to list"), presentation.Plain)
		add(tr("Close and quit"), presentation.Heading)
		add(tr("Esc / Ctrl-C  Cancel"), presentation.Plain)
	} else {
		for _, f := range v.selectedFields() {
			if f.Value == "" && (f.Label == "Status" || f.Label == "Group" || f.Label == "Tags") {
				continue
			}
			add(v.fieldLine(f), f.Role)
		}
	}
	want := max(64, render.Width(footer)+6)
	for _, f := range fields {
		want = max(want, render.Width(f.Text)+6)
	}
	card := min(width, want)
	x += (width - card) / 2
	width = card
	pad := 3
	if height < 15 {
		pad = 1
	}
	inner := width - 2*pad
	var lines []string
	for _, f := range fields {
		label, value, ok := strings.Cut(f.Text, tr(": "))
		if v.panel == selectorDetails && ok && render.Width(f.Text) <= inner {
			style := selectorStyle(f.Role)
			if label == tr("Name") {
				style = "[::b]"
			}
			lines = append(lines, tint(presentation.Accent)+tview.Escape(label+tr(": "))+"[-]"+style+tview.Escape(value))
			continue
		}
		for _, part := range presentation.Wrap(f.Text, inner) {
			lines = append(lines, selectorStyle(f.Role)+tview.Escape(part))
		}
	}
	header := 3
	if height < 15 {
		header = 1
	}
	v.panelPage = height - header - 2
	v.panelLimit = max(0, len(lines)-v.panelPage)
	v.offset = min(v.offset, v.panelLimit)
	end := min(len(lines), v.offset+v.panelPage)
	h := end - v.offset + header + 2
	y += (height - h) / 2
	top, base := presentation.SearchEdges(width)
	border := tint(presentation.RuleColor)
	printSelectorCell(screen, top, border, x, y, width)
	printSelectorCell(screen, base, border, x, y+h-1, width)
	for row := y + 1; row < y+h-1; row++ {
		printSelectorCell(screen, "│", border, x, row, 1)
		printSelectorCell(screen, "│", border, x+width-1, row, 1)
	}
	if header == 1 {
		printSelectorCell(screen, title, selectorStyle(presentation.Heading), x+2, y, width-4)
	} else {
		printSelectorLine(screen, pickerTitle(title, width-6), x+3, y+1, width-6)
		printSelectorLine(screen, presentation.Rule(width-6, func(color, part string) string { return tint(color) + part }), x+3, y+2, width-6)
	}
	for i, line := range lines[v.offset:end] {
		printSelectorLine(screen, line, x+pad, y+header+i, inner)
	}
	if v.panelLimit > 0 {
		info := fmt.Sprintf("↑↓  %d–%d / %d", v.offset+1, end, len(lines))
		printSelectorCell(screen, info, "", x+width-3-render.Width(info), y+h-1, render.Width(info))
	}
	printSelectorLine(screen, pickerKeys(footer), x+2, y+h-2, width-4)
}
