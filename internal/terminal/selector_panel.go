package terminal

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
		interaction.Field("Name", item.Name), interaction.Field("API Server", selectorServer(item)), interaction.Field("Context", item.Context),
		interaction.Field("Namespace", interaction.SelectorNamespace(item, v.lang)), interaction.Field("User", item.User),
		{Label: "Status", Value: selectorStatus(item, v.lang), Role: presentation.Failure},
		interaction.Field("Group", item.Group), interaction.Field("Tags", strings.Join(item.Tags, ", ")),
	}
}

func (v *selectorView) fieldLine(f interaction.DetailField) string {
	tr := v.lang.Text
	return tr(f.Label) + tr(":") + presentation.Bilingual(v.lang, " ", "") + selectorValue(f.Value)
}

func (v *selectorView) drawSummary(screen tcell.Screen, x, y, width, height int) {
	tr := v.lang.Text
	headingY := y
	for _, f := range v.selectedFields() {
		if f.Value == "" || f.Label == "Group" || f.Label == "Tags" || f.Label == "Status" {
			continue
		}
		visible := false
		for i, col := range v.columns {
			if col.label != f.Label {
				continue
			}
			shown, full := v.cells[v.current][i], selectorValue(f.Value)
			// 序号本身不代表名称被截断。
			if shown == full || (f.Label == "Name" && shown == full+fmt.Sprintf(" #%d", v.visible[v.current]+1)) {
				visible = true
			}
			break
		}
		if visible {
			continue
		}
		lines := presentation.Wrap(v.fieldLine(f), width-4)
		// 放不下的完整字段仍可在同一选中项的 Tab 详情中滚动查看。
		if len(lines) >= height {
			continue
		}
		for _, text := range lines {
			y++
			height--
			printSelectorCell(screen, text, "", x+4, y, width-4)
		}
	}
	title, hint := tr("Selected context"), tr("Tab Full details")
	heading := tview.Escape(hint)
	if y > headingY && render.Width(title+"  ·  "+hint) <= width-2 {
		heading = selectorStyle(presentation.Heading) + tview.Escape(title) + "[::-]  ·  " + heading
	}
	printSelectorLine(screen, heading, x+2, headingY, width-2)
}

func (v *selectorView) drawPanel(screen tcell.Screen, x, y, width, height int) {
	screen.HideCursor()
	tr := v.lang.Text
	var lines []presentation.Note
	add := func(text string, role presentation.Role) {
		for _, part := range presentation.Wrap(text, width-2) {
			lines = append(lines, presentation.Note{Text: part, Role: role})
		}
	}
	title, footer := tr("Selected context"), tr("Tab Back")+"  "+tr("Esc Cancel")+"  "+tr("? Help")
	if v.panel == selectorHelp {
		title, footer = tr("Keyboard shortcuts"), tr("Esc Cancel")+"  "+tr("? Back")
		add(tr("Navigation"), presentation.Heading)
		add(tr("↑↓ / PgUp PgDn  Move or page"), presentation.Plain)
		add(tr("Home/End  First/last in the list"), presentation.Plain)
		add(tr("Enter Select"), presentation.Plain)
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
	printSelectorCell(screen, title, selectorStyle(presentation.Heading), x, y, width)
	v.panelPage = height - 3
	v.panelLimit = max(0, len(lines)-v.panelPage)
	v.offset = min(v.offset, v.panelLimit)
	end := min(len(lines), v.offset+v.panelPage)
	for i, line := range lines[v.offset:end] {
		printSelectorCell(screen, line.Text, selectorStyle(line.Role), x+2, y+1+i, width-2)
	}
	if v.panelLimit > 0 {
		info := fmt.Sprintf("↑↓  %d–%d / %d", v.offset+1, end, len(lines))
		printSelectorCell(screen, info, "", x, y+height-2, width)
	}
	printSelectorCell(screen, footer, "", x, y+height-1, width)
}
