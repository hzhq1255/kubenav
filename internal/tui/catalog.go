package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (u *terminalUI) reload(prefer []string) error {
	rows, err := u.backend.Directory.Catalog()
	if err != nil {
		u.catalogStale, u.reloadFocus = true, prefer
		return err
	}
	u.catalogStale, u.reloadFocus = false, nil
	u.rows = rows
	u.globalID = u.backend.Environment.DefaultID()
	scope, scopeErr := u.backend.Runtime.Scope()
	switch {
	case scopeErr != nil:
		u.switchScope = u.backend.Lang.Text("u: blocked")
	case scope == "global":
		u.switchScope = u.backend.Lang.Text("u: global")
	default:
		u.switchScope = u.backend.Lang.Text("u: session")
	}
	// 首帧由 resize 按实际窗口尺寸构建，避免先按最小宽度生成整张表。
	if u.frameWidth != 0 {
		u.renderRows(prefer)
	}
	return nil
}

// 只重绘全局标记，保留目录里已核对的配置摘要和勾选。
func (u *terminalUI) syncDefault() bool {
	id := u.backend.Environment.DefaultID()
	if id == u.globalID {
		return false
	}
	u.globalID = id
	u.renderRows(nil)
	return true
}

func (u *terminalUI) selected() (environment.Item, bool) {
	row, _ := u.table.GetSelection()
	if index, ok := u.rowIndex[row]; ok {
		return u.visible[index], true
	}
	return environment.Item{}, false
}

// catalogDisplayNames 只改显示名称：原名重复沿用出现顺序的 [n]，
// 截断冲突使用目录初始位置的 #n；最终再校验，避免不同组加后缀后再次撞名。
func catalogDisplayNames(rows []environment.Item, width int) (map[string]string, map[string]string) {
	names := make(map[string]string, len(rows))
	suffixes := make(map[string]string)
	if width <= 0 {
		return names, suffixes
	}
	counts := make(map[string]int, len(rows))
	numbers := make([]int, len(rows))
	original := make([]string, len(rows))
	for i, item := range rows {
		name := presentation.Display(item.Name)
		original[i] = name
		counts[name]++
		numbers[i] = counts[name]
	}
	clipped := presentation.ClipNames(original, width)
	for i, name := range original {
		if counts[name] > 1 {
			tag := fmt.Sprintf(" [%d]", numbers[i])
			suffixes[rows[i].ID] = tag
			clipped[i] = render.Clip(name, width-render.Width(tag), false, "…") + tag
		}
	}
	presentation.ResolveNameConflicts(len(rows), func(i int) string {
		return strings.TrimRight(clipped[i], " ")
	}, func(i int) {
		clipped[i], suffixes[rows[i].ID] = presentation.NumberedName(original[i], width, i, false)
	})
	for i, item := range rows {
		names[item.ID] = clipped[i]
	}
	return names, suffixes
}

func (u *terminalUI) renderCatalogHeader() {
	tr := u.backend.Lang.Text
	global := tr("Outside the library or unset")
	if u.globalID != "" {
		global = tr("Not in this catalog snapshot")
	}
	for _, item := range u.rows {
		if item.ID == u.globalID {
			global = item.Name
			break
		}
	}
	prefix := u.label("Global default")
	product := "  /  " + tr("Context library")
	if render.Width("◆ KubeNav"+product+"  ·  "+u.switchScope) > u.frameWidth {
		product = ""
	}
	defaultLine := prefix + render.Clip(presentation.Display(global), max(1, u.frameWidth-render.Width(prefix)), false, "…")
	u.renderHeader(product, defaultLine)
}

func (u *terminalUI) renderRows(prefer []string) {
	previous, _ := u.selected()
	offset, _ := u.table.GetOffset()
	u.visible = environment.Filter{Query: u.query, Group: u.group, Status: u.probeStatus}.Apply(u.rows)
	// 空态只有不可选的说明行，避免导航键在表格中反复查找可选单元格。
	u.table.SetSelectable(len(u.visible) > 0, false)
	u.rowIndex = make(map[int]int, len(u.visible))
	u.rowFocus = -1
	u.table.Clear().SetOffset(offset, 0)
	width := max(u.innerWidth, 34)
	tr := u.backend.Lang.Text
	u.renderCatalogHeader()
	u.renderFilters(width)
	if len(u.visible) == 0 {
		text := "No contexts match. Press / to change your search or x to clear filters."
		if len(u.rows) == 0 {
			text = "The library is empty. Press a or choose Import to add kubeconfigs."
		}
		for i, line := range presentation.Wrap(tr(text), width) {
			u.table.SetCell(i, 0, tuiCell(u.theme.paint(line, presentation.Plain)).SetSelectable(false))
		}
		u.table.SetOffset(0, 0).Select(0, 0)
		u.fitCatalogHeight()
		u.renderDetails()
		u.renderKeys()
		return
	}

	widths, columns := u.catalogColumns(width)
	var heading catalogListValues
	for i, col := range interaction.CatalogListColumns() {
		heading[i] = tr(col.Label)
	}
	u.table.SetCell(0, 0, tuiCell("     "+u.catalogLine(heading, widths, columns, nil, "   ", "")).SetSelectable(false))
	names, suffixes := catalogDisplayNames(u.rows, widths[interaction.CatalogListName])
	byID := make(map[string]int, len(u.visible))
	row := 1
	for i, item := range u.visible {
		status := item.Status()
		values := interaction.CatalogFields(item, u.backend.Lang, tr(status))
		values[interaction.CatalogListName] = names[item.ID]
		mark := interaction.CurrentMark(item.ID, u.globalID)
		if mark == "" {
			mark = " "
		}
		check := "   "
		if _, checked := u.checked[item.ID]; checked {
			check = "[x]"
		}
		text := u.theme.tone(presentation.DefaultColor, "[::b]"+mark+" [::-]") + u.catalogLine(values, widths, columns, &item, check, suffixes[item.ID])
		u.table.SetCell(row, 0, tuiCell(u.theme.directoryCursor(false)+text).SetReference(text))
		u.rowIndex[row], byID[item.ID] = i, row
		row++
		if !slices.Contains(columns, interaction.CatalogListProbe) {
			for _, line := range presentation.Wrap(u.label("Status")+tr(status), width-4) {
				u.table.SetCell(row, 0, tuiCell("    "+u.theme.paint(line, interaction.CatalogListStatusRole(status))).SetSelectable(false))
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
	u.renderCatalogHeight()
}

func (u *terminalUI) renderCatalogHeight() {
	u.fitCatalogHeight()
	u.renderDetails()
	u.renderKeys()
}

func (u *terminalUI) fitCatalogHeight() {
	// 窄屏的状态可能独占续行，按实际表格高度保留空间。
	rows := u.headerRows + u.keyRows + u.filterRows + u.table.GetRowCount() + 4
	top, bottom := presentation.ListPadding(u.height, max(24, len(u.rows)+16), max(24, rows))
	u.root.SetBorderPadding(top, bottom, 0, 0)
}

func (u *terminalUI) catalogNoteRows() int {
	return max(0, u.height-u.headerRows-u.keyRows-tuiMinCatalogTableRows)
}

func (u *terminalUI) catalogColumns(width int) (widths [interaction.CatalogListColumnCount]int, columns []int) {
	const marks = 9 // 光条、光标、默认标记，以及名称右侧的勾选栏。
	lang := u.backend.Lang
	columns = []int{interaction.CatalogListName, interaction.CatalogListProbe}
	remaining := width - marks - 2
	statusWidth := render.Width(lang.Text("Status"))
	for _, item := range u.visible {
		statusWidth = max(statusWidth, render.Width(lang.Text(item.Status())))
	}
	if remaining-statusWidth < 12 {
		// 小于常用屏宽时，不截断错误状态，改到续行。
		return [interaction.CatalogListColumnCount]int{interaction.CatalogListName: width - marks}, []int{interaction.CatalogListName}
	}
	nameIdeal := max(12, render.Width(lang.Text("Name")))
	for _, item := range u.visible {
		nameIdeal = max(nameIdeal, render.Width(presentation.Display(item.Name)))
	}
	nameWidth := min(nameIdeal, 30, remaining-statusWidth)
	widths[interaction.CatalogListName], widths[interaction.CatalogListProbe] = nameWidth, statusWidth
	remaining -= nameWidth + statusWidth
	add := func(col int) {
		spec := interaction.CatalogListColumns()[col]
		ideal := 0
		for _, item := range u.visible {
			ideal = max(ideal, render.Width(presentation.Display(interaction.CatalogValue(item, col, lang))))
		}
		if ideal == 0 && col != interaction.CatalogListNamespace {
			return
		}
		labelWidth := render.Width(lang.Text(spec.Label))
		ideal = max(ideal, labelWidth)
		minWidth := min(ideal, max(spec.Min, labelWidth))
		if remaining >= minWidth+2 {
			widths[col] = min(ideal, spec.Max, remaining-2)
			remaining -= widths[col] + 2
			columns = append(columns, col)
		}
	}
	if u.width >= presentation.Narrow {
		add(interaction.CatalogListNamespace)
	}
	if u.width >= presentation.Wide {
		add(interaction.CatalogListAPI)
		add(interaction.CatalogListGroup)
		add(interaction.CatalogListTags)
		add(interaction.CatalogListVersion)
	}
	// 先为切换目标预留地址，再按共用列序绘制。
	slices.Sort(columns)
	nameLimit := 30
	if width > 120 {
		nameLimit = max(nameLimit, nameIdeal)
	}
	widths[interaction.CatalogListName] += min(remaining, nameLimit-widths[interaction.CatalogListName])
	if width > 120 {
		remaining = width - marks - 2*(len(columns)-1)
		for _, col := range columns {
			remaining -= widths[col]
		}
		space := presentation.ColumnSpace(remaining, len(columns))
		for _, col := range columns[:len(columns)-1] {
			widths[col] += space
		}
	}
	return widths, columns
}

type catalogListValues = interaction.CatalogValues

func (u *terminalUI) catalogLine(values catalogListValues, widths [interaction.CatalogListColumnCount]int, columns []int, item *environment.Item, check, suffix string) string {
	var text strings.Builder
	words := environment.SearchWords(u.query)
	for i, col := range columns {
		if i > 0 {
			text.WriteString("  ")
		}
		value := render.Clip(presentation.Display(orDash(values[col])), widths[col], col == interaction.CatalogListAPI, "…")
		switch {
		case item == nil:
			text.WriteString(u.theme.paint(value, presentation.Heading))
		case col == interaction.CatalogListProbe:
			color := presentation.StatusColor(interaction.CatalogListStatusRole(item.Status()))
			text.WriteString(u.theme.tone(color, "[::b]"+u.theme.paint(value, presentation.Plain)+"[::-]"))
		case col == interaction.CatalogListName:
			text.WriteString(u.theme.match(strings.TrimSuffix(value, suffix), item.Name, "", words))
			text.WriteString(u.theme.paint(suffix, presentation.Plain))
		case col == interaction.CatalogListTags:
			text.WriteString(u.theme.tags(value, item.Tags, words))
		case col == interaction.CatalogListGroup:
			text.WriteString(u.theme.match(value, values[col], presentation.GroupColor, words))
		case col == interaction.CatalogListNamespace:
			text.WriteString(u.theme.tone(presentation.Accent, u.theme.paint(value, presentation.Plain)))
		case col == interaction.CatalogListAPI:
			text.WriteString(u.theme.tone(presentation.Muted, u.theme.paint(value, presentation.Plain)))
		default:
			text.WriteString(u.theme.paint(value, presentation.Plain))
		}
		if i < len(columns)-1 || col == interaction.CatalogListName {
			text.WriteString(strings.Repeat(" ", widths[col]-render.Width(value)))
		}
		if col == interaction.CatalogListName {
			text.WriteString(" " + u.theme.paint(check, presentation.Plain))
		}
	}
	return text.String()
}

func (u *terminalUI) renderFilters(width int) {
	count := u.backend.Lang.Format("%d contexts", len(u.rows))
	if u.query != "" || u.group != "" || u.probeStatus != "" {
		count = u.backend.Lang.Format("%d/%d contexts", len(u.visible), len(u.rows))
	} else if len(u.rows) == 1 {
		count = u.backend.Lang.Text("1 context")
	}
	role := presentation.Heading
	if u.table.HasFocus() {
		role = presentation.Focus
	}
	title := u.backend.Lang.Text("Contexts")
	scope := title + "  " + count
	parts := []string{scope}
	if len(u.checked) > 0 {
		hidden, missing := u.checkedOutsideView()
		tr := u.backend.Lang.Text
		parts = append(parts, fmt.Sprintf(tr("%d checked"), len(u.checked)), fmt.Sprintf(tr("%d hidden by filters"), hidden))
		if missing > 0 {
			parts = append(parts, fmt.Sprintf(tr("%d missing"), missing))
		}
	}
	lines := tuiPack(parts, width)
	lines[0] = u.theme.paint(title, role) + u.theme.paint(strings.TrimPrefix(lines[0], title), presentation.Plain)
	for i := 1; i < len(lines); i++ {
		lines[i] = u.theme.paint(lines[i], presentation.Plain)
	}
	var active []string
	query := u.query
	if u.headerRows > 2 {
		query = ""
	}
	for _, f := range []interaction.DetailField{interaction.Field("Search", query), interaction.Field("Group", u.group), interaction.Field("Probe", u.backend.Lang.Text(u.probeStatus))} {
		if f.Value != "" {
			label := u.label(f.Label)
			active = append(active, label+render.Clip(presentation.Display(f.Value), width-render.Width(label), false, "…"))
		}
	}
	for _, row := range tuiPack(active, width) {
		lines = append(lines, u.theme.paint(row, presentation.Plain))
	}
	u.filter.SetText(strings.Join(lines, "\n"))
	u.filterRows = len(lines)
	u.catalog.ResizeItem(u.filter, u.filterRows, 0)
}

func (u *terminalUI) entryFields(item environment.Item) [][]interaction.DetailField {
	item.Server = kube.ServerOrigin(item.Server)
	return interaction.EntryDetails(u.backend.Lang, item, u.globalID, u.backend.Directory.ConfigPath(item.ID))
}

func (u *terminalUI) renderDetails() {
	item, ok := u.selected()
	if !ok {
		u.details.SetText("")
		u.catalog.ResizeItem(u.details, 0, 0)
		return
	}
	width := max(u.innerWidth, 34)
	title := "◇ " + u.label("Selected context")
	lines := []string{u.theme.tone(presentation.Accent, "[::b]"+u.theme.paint(title+render.Clip(presentation.Display(item.Name), width-render.Width(title), false, "…"), presentation.Plain)+"[::-]")}
	target := interaction.TargetSummary(item, u.backend.Lang)
	fields := []interaction.DetailField{target.Context, target.Namespace, target.Server, target.User}
	if u.width < presentation.Narrow {
		fields[0], fields[1] = fields[1], fields[0]
	}
	var summaries []string
	for _, f := range fields {
		label := u.label(f.Label)
		summaries = append(summaries, label+render.Clip(presentation.Display(orDash(f.Value)), width-render.Width(label), f.Label == "API Server", "…"))
	}
	for _, line := range tuiPack(summaries, width) {
		lines = append(lines, u.theme.paint(line, presentation.Plain))
	}
	available := max(0, u.catalogNoteRows()-u.filterRows)
	height := min(available, 3)
	if available >= 4 && u.height >= 18 {
		height = 4
		lines = append([]string{u.theme.tone(presentation.Muted, strings.Repeat("─", width))}, lines...)
	}
	if u.height < 16 {
		height = min(height, 2)
	}
	u.catalog.ResizeItem(u.details, height, 0)
	u.details.SetText(strings.Join(lines[:min(height, len(lines))], "\n"))
}
