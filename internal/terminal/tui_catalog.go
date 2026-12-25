package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
)

func (u *terminalUI) reload(prefer []string) error {
	rows, err := u.backend.directory.Catalog()
	if err != nil {
		return err
	}
	u.rows = rows
	u.globalID = u.backend.environment.DefaultID()
	scope, scopeErr := u.backend.runtime.Scope()
	switch {
	case scopeErr != nil:
		u.switchScope = tuiCopy(u.backend.lang, "u: blocked", "u: 禁止切换")
	case scope == "global":
		u.switchScope = tuiCopy(u.backend.lang, "u: global", "u: 全局")
	default:
		u.switchScope = tuiCopy(u.backend.lang, "u: session", "u: 会话")
	}
	u.renderRows(prefer)
	return nil
}

func (u *terminalUI) selected() (directory.Item, bool) {
	row, _ := u.table.GetSelection()
	if index, ok := u.rowIndex[row]; ok {
		return u.visible[index], true
	}
	return directory.Item{}, false
}

// catalogDisplayNames 只改显示名称：原名重复沿用出现顺序的 [n]，
// 截断冲突使用目录初始位置的 #n；最终再校验，避免不同组加后缀后再次撞名。
func catalogDisplayNames(rows []directory.Item, width int) map[string]string {
	names := make(map[string]string, len(rows))
	if width <= 0 {
		return names
	}
	counts := make(map[string]int, len(rows))
	numbers := make(map[string]int, len(rows))
	positions := make(map[string]int, len(rows))
	for i, item := range rows {
		name := display(item.Name)
		counts[name]++
		numbers[item.ID] = counts[name]
		positions[item.ID] = i + 1
	}
	global := make(map[string]bool, len(rows))
	formatName := func(item directory.Item) string {
		name := display(item.Name)
		tag := ""
		switch {
		case global[item.ID]:
			tag = fmt.Sprintf(" #%d", positions[item.ID])
		case counts[name] > 1:
			tag = fmt.Sprintf(" [%d]", numbers[item.ID])
		}
		if tag == "" {
			return render.Clip(name, width, false, "…")
		}
		return render.Clip(name, width-render.Width(tag), false, "…") + tag
	}
	for {
		groups := make(map[string][]string, len(rows))
		for _, item := range rows {
			name := formatName(item)
			groups[name] = append(groups[name], item.ID)
		}
		changed := false
		for _, ids := range groups {
			if len(ids) < 2 {
				continue
			}
			for _, id := range ids {
				if !global[id] {
					global[id], changed = true, true
				}
			}
		}
		if !changed {
			break
		}
	}
	for _, item := range rows {
		names[item.ID] = formatName(item)
	}
	return names
}

func (u *terminalUI) renderRows(prefer []string) {
	previous, _ := u.selected()
	offset, _ := u.table.GetOffset()
	u.visible = directory.Filter{Query: u.query, Group: u.group, Status: u.probeStatus}.Apply(u.rows)
	u.rowIndex = make(map[int]int, len(u.visible))
	u.rowFocus = -1
	u.table.Clear().SetOffset(offset, 0)
	width := max(u.innerWidth, 34)
	tr := u.backend.lang.Text
	global := tr("Outside the library or unset")
	for _, item := range u.rows {
		if item.ID == u.globalID {
			global = item.Name
			break
		}
	}
	prefix := u.label("Global default")
	product := tuiCopy(u.backend.lang, "Context library", "Kubernetes 配置库")
	if render.Width(product)+render.Width(u.switchScope)+15 > u.width {
		product = ""
	} else {
		product = "  /  " + product
	}
	u.header.SetText(u.theme.paint("KubeNav", uiHeading) + u.theme.paint(product+"  ·  "+u.switchScope, uiPlain) + "\n" +
		u.theme.paint(prefix+render.Clip(display(global), max(1, u.width-2-render.Width(prefix)), false, "…"), uiPlain))
	u.renderFilters(width)
	if len(u.visible) == 0 {
		text := "No contexts match. Press / to change your search or x to clear filters."
		if len(u.rows) == 0 {
			text = "The library is empty. Press a or choose Import to add kubeconfigs."
		}
		for i, line := range tuiWrap(tr(text), width) {
			u.table.SetCell(i, 0, tuiCell(u.theme.paint(line, uiPlain)).SetSelectable(false))
		}
		u.table.Select(0, 0)
		u.legend.SetText("")
		u.legendRows = 0
		u.catalog.ResizeItem(u.legend, 0, 0)
		u.renderDetails()
		u.renderKeys()
		return
	}

	widths, columns := u.catalogColumns(width)
	var heading catalogListValues
	for i, col := range catalogListColumns {
		heading[i] = tr(col.label)
	}
	u.table.SetCell(0, 0, tuiCell("    "+u.catalogLine(heading, widths, columns, uiPlain, true, "   ")).SetSelectable(false))
	names := catalogDisplayNames(u.rows, widths[catalogListName])
	var marked bool
	byID := make(map[string]int, len(u.visible))
	row := 1
	for i, item := range u.visible {
		status := item.Status()
		values := catalogListValues{
			names[item.ID], selectorNamespace(item, u.backend.lang), tr(status),
			kube.ServerOrigin(item.Server), item.Group, strings.Join(item.Tags, ", "),
		}
		mark := currentMark(item.ID, u.globalID)
		marked = marked || mark != ""
		if mark == "" {
			mark = " "
		}
		check := "[ ]"
		if _, checked := u.checked[item.ID]; checked {
			check = "[x]"
		}
		text := u.theme.paint(mark+" ", uiHeading) + u.catalogLine(values, widths, columns, catalogListStatusRole(status), false, check)
		u.table.SetCell(row, 0, tuiCell(u.theme.cursor(false)+text).SetReference(text))
		u.rowIndex[row], byID[item.ID] = i, row
		row++
		if !slices.Contains(columns, catalogListProbe) {
			for _, line := range tuiWrap(u.label("Status")+tr(status), width-4) {
				u.table.SetCell(row, 0, tuiCell("    "+u.theme.paint(line, catalogListStatusRole(status))).SetSelectable(false))
				row++
			}
		}
	}
	cursor := 1
	if row := byID[previous.ID]; row != 0 {
		cursor = row
	}
	for _, id := range prefer {
		if row := byID[id]; row != 0 {
			cursor = row
			break
		}
	}
	u.table.Select(cursor, 0)
	u.renderFocus()
	u.renderLegend(width, marked)
	u.renderDetails()
	u.renderKeys()
}

func (u *terminalUI) catalogNoteRows() int {
	return max(0, u.height-tuiHeaderRows-tuiKeyRows-tuiMinCatalogTableRows)
}

func (u *terminalUI) renderLegend(width int, marked bool) {
	tr := u.backend.lang.Text
	defaultMark := tr("* = global default")
	legend := tr("Probe results are historical.")
	if marked {
		legend = defaultMark + "  ·  " + legend
	}
	lines := tuiWrap(legend, width)
	budget := u.catalogNoteRows() - u.filterRows
	if len(lines) > budget {
		// 行高不足时保留焦点与筛选计数，图例优先说明可见条目上的 *。
		lines = nil
		if marked && budget > 0 {
			lines = []string{defaultMark}
		}
	}
	u.legendRows = len(lines)
	u.legend.SetText(u.theme.paint(strings.Join(lines, "\n"), uiPlain))
	u.catalog.ResizeItem(u.legend, u.legendRows, 0)
}

func (u *terminalUI) catalogColumns(width int) (widths [catalogListColumnCount]int, columns []int) {
	const marks = 8 // 光标、默认标记，以及名称右侧的勾选栏。
	lang := u.backend.lang
	columns = []int{catalogListName, catalogListProbe}
	remaining := width - marks - 2
	statusWidth := render.Width(lang.Text("Status"))
	for _, item := range u.visible {
		statusWidth = max(statusWidth, render.Width(lang.Text(item.Status())))
	}
	if remaining-statusWidth < 12 {
		// 小于常用屏宽时，不截断错误状态，改到续行。
		return [catalogListColumnCount]int{catalogListName: width - marks}, []int{catalogListName}
	}
	nameIdeal := max(12, render.Width(lang.Text("Name")))
	for _, item := range u.visible {
		nameIdeal = max(nameIdeal, render.Width(display(item.Name)))
	}
	nameWidth := min(nameIdeal, 30, remaining-statusWidth)
	widths[catalogListName], widths[catalogListProbe] = nameWidth, statusWidth
	remaining -= nameWidth + statusWidth
	add := func(col, minWidth, maxWidth int, value func(directory.Item) string) {
		ideal := 0
		for _, item := range u.visible {
			ideal = max(ideal, render.Width(display(value(item))))
		}
		if ideal == 0 && col != catalogListNamespace {
			return
		}
		ideal = max(ideal, render.Width(lang.Text(catalogListColumns[col].label)))
		minWidth = min(ideal, max(minWidth, render.Width(lang.Text(catalogListColumns[col].label))))
		if remaining >= minWidth+2 {
			widths[col] = min(ideal, maxWidth, remaining-2)
			remaining -= widths[col] + 2
			columns = append(columns, col)
		}
	}
	if u.width >= uiNarrow {
		add(catalogListNamespace, 10, 20, func(item directory.Item) string { return selectorNamespace(item, lang) })
	}
	if u.width >= uiWide {
		add(catalogListAPI, 23, 42, func(item directory.Item) string { return kube.ServerOrigin(item.Server) })
		add(catalogListGroup, 8, 14, func(item directory.Item) string { return item.Group })
		add(catalogListTags, 10, 18, func(item directory.Item) string { return strings.Join(item.Tags, ", ") })
	}
	widths[catalogListName] += min(remaining, 30-widths[catalogListName])
	return widths, columns
}

func (u *terminalUI) catalogLine(values catalogListValues, widths [catalogListColumnCount]int, columns []int, statusRole uiRole, heading bool, check string) string {
	var text strings.Builder
	for i, col := range columns {
		if i > 0 {
			text.WriteString("  ")
		}
		value := render.Clip(display(orDash(values[col])), widths[col], col == catalogListAPI, "…")
		role := uiPlain
		switch {
		case heading:
			role = uiHeading
		case col == catalogListProbe:
			role = statusRole
		}
		text.WriteString(u.theme.paint(value, role))
		if i < len(columns)-1 || col == catalogListName {
			text.WriteString(strings.Repeat(" ", widths[col]-render.Width(value)))
		}
		if col == catalogListName {
			text.WriteString(" " + u.theme.paint(check, uiPlain))
		}
	}
	return text.String()
}

func (u *terminalUI) renderFilters(width int) {
	count := tuiCopy(u.backend.lang, "%d/%d contexts", "%d/%d 个环境")
	role := uiHeading
	if u.table.HasFocus() {
		role = uiFocus
	}
	title := u.backend.lang.Text("Contexts")
	scope := title + "  " + fmt.Sprintf(count, len(u.visible), len(u.rows))
	parts := []string{scope}
	if len(u.checked) > 0 {
		hidden, missing := u.checkedOutsideView()
		tr := u.backend.lang.Text
		parts = append(parts, fmt.Sprintf(tr("%d checked"), len(u.checked)), fmt.Sprintf(tr("%d hidden by filters"), hidden))
		if missing > 0 {
			parts = append(parts, fmt.Sprintf(tr("%d missing"), missing))
		}
	}
	lines := tuiPack(parts, width)
	lines[0] = u.theme.paint(title, role) + u.theme.paint(strings.TrimPrefix(lines[0], title), uiPlain)
	for i := 1; i < len(lines); i++ {
		lines[i] = u.theme.paint(lines[i], uiPlain)
	}
	var active []string
	for _, f := range []detailField{field("Search", u.query), field("Group", u.group), field("Probe", u.backend.lang.Text(u.probeStatus))} {
		if f.value != "" {
			label := u.label(f.label)
			active = append(active, label+render.Clip(display(f.value), width-render.Width(label), false, "…"))
		}
	}
	for _, row := range tuiPack(active, width) {
		lines = append(lines, u.theme.paint(row, uiPlain))
	}
	u.filter.SetText(strings.Join(lines, "\n"))
	u.filterRows = len(lines)
	u.catalog.ResizeItem(u.filter, u.filterRows, 0)
}

func (u *terminalUI) entryFields(item directory.Item) [][]detailField {
	item.Server = kube.ServerOrigin(item.Server)
	return entryDetails(u.backend.lang, item, u.globalID, u.backend.directory.ConfigPath(item.ID))
}

func (u *terminalUI) renderDetails() {
	item, ok := u.selected()
	if !ok {
		u.details.SetText("")
		u.catalog.ResizeItem(u.details, 0, 0)
		return
	}
	width := max(u.innerWidth, 34)
	title := u.label("Selected context")
	lines := []string{u.theme.paint(title, uiHeading) + u.theme.paint(render.Clip(display(item.Name), width-render.Width(title), false, "…"), uiPlain)}
	groups := u.entryFields(item)
	fields := []detailField{groups[1][0], groups[1][3], groups[1][1], groups[1][4]}
	if u.width < uiNarrow {
		fields[0], fields[1] = fields[1], fields[0]
	}
	var summaries []string
	for _, f := range fields {
		label := u.label(f.label)
		summaries = append(summaries, label+render.Clip(display(orDash(f.value)), width-render.Width(label), f.label == "API Server", "…"))
	}
	for _, line := range tuiPack(summaries, width) {
		lines = append(lines, u.theme.paint(line, uiPlain))
	}
	available := max(0, u.catalogNoteRows()-u.filterRows-u.legendRows)
	height := min(len(lines), available, 3)
	if u.height < 16 {
		height = min(height, 2)
	}
	u.catalog.ResizeItem(u.details, height, 0)
	u.details.SetText(strings.Join(lines[:height], "\n"))
}
