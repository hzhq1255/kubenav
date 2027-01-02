package ls

import (
	"fmt"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

const (
	catalogListIndent = "  "
	catalogListGap    = "  "
)

const (
	catalogListVersion        = interaction.CatalogListVersion
	catalogListCLIColumnCount = interaction.CatalogListColumnCount
)

func catalogListCLISpec(col int) interaction.CatalogListColumnSpec {
	switch col {
	case interaction.CatalogListProbe:
		return interaction.CatalogListColumnSpec{Label: "Availability", Min: 12, Max: 44}
	default:
		return interaction.CatalogListColumns()[col]
	}
}

type catalogListRow struct {
	values [catalogListCLIColumnCount]string
	mark   string
	role   presentation.Role
}

type catalogListLayout struct {
	view.UI
	columns []int
	widths  [catalogListCLIColumnCount]int
	details bool
}

func catalogListHeadingText(lang i18n.Language, col int) string {
	label := lang.Text(catalogListCLISpec(col).Label)
	if lang == i18n.English {
		label = strings.ToUpper(label)
	}
	return label
}

func catalogListColumnsFit(columns []int, widths [catalogListCLIColumnCount]int, width int) bool {
	budget := width - len(catalogListIndent) - len(catalogListGap)*(len(columns)-1)
	total := 0
	for _, col := range columns {
		spec := catalogListCLISpec(col)
		requested := min(widths[col], spec.Max)
		if col == interaction.CatalogListAPI {
			// 宽屏可中截地址，只需预留最小预算；名称和其他列仍按完整宽度判断。
			requested = min(requested, spec.Min)
		}
		total += requested
	}
	return total <= budget
}

func catalogRows(defaultID string, items []environment.Item, now time.Time, lang i18n.Language) []catalogListRow {
	rows := make([]catalogListRow, 0, len(items))
	for _, item := range items {
		label, role := interaction.CatalogAvailability(item, now, lang)
		row := catalogListRow{
			values: interaction.CatalogFields(item, lang, label),
			mark:   interaction.CurrentMark(item.ID, defaultID), role: role,
		}
		for i, value := range row.values {
			row.values[i] = presentation.Display(strings.TrimSpace(value))
		}
		rows = append(rows, row)
	}
	return rows
}

func printCatalog(u view.UI, rows []catalogListRow) {
	lang := u.Lang
	if len(rows) == 0 {
		u.Note(lang.Text("No matching contexts. Change the query or filters."), presentation.Plain)
		return
	}
	layout := catalogListLayout{UI: u, columns: []int{interaction.CatalogListName, interaction.CatalogListNamespace, interaction.CatalogListProbe}}
	if u.Width < presentation.Narrow {
		layout.columns = []int{interaction.CatalogListName, interaction.CatalogListProbe}
	}
	var hasGroup, hasTags, hasVersion bool
	for _, row := range rows {
		hasGroup = hasGroup || row.values[interaction.CatalogListGroup] != ""
		hasTags = hasTags || row.values[interaction.CatalogListTags] != ""
		hasVersion = hasVersion || row.values[catalogListVersion] != ""
	}
	wide := u.Width >= presentation.Wide
	layout.details = !wide
	if wide {
		if hasGroup {
			layout.columns = append(layout.columns, interaction.CatalogListGroup)
		}
		if hasTags {
			layout.columns = append(layout.columns, interaction.CatalogListTags)
		}
		if hasVersion {
			layout.columns = append(layout.columns, catalogListVersion)
		}
		layout.columns = append(layout.columns, interaction.CatalogListAPI)
	}
	var heading catalogListRow
	for _, col := range layout.columns {
		heading.values[col] = catalogListHeadingText(lang, col)
	}
	// 同排判断与最终分配共用含重名编号的实测宽度。
	widths := layout.contentWidths(heading, rows)
	if wide && (hasGroup || hasTags || hasVersion) && !catalogListColumnsFit(layout.columns, widths, u.Width) {
		layout.columns = []int{interaction.CatalogListName, interaction.CatalogListNamespace, interaction.CatalogListProbe, interaction.CatalogListAPI}
		layout.details = true
	}
	u.ReportHeading(fmt.Sprintf(lang.Text("Managed entries  %d"), len(rows)))
	ruleWidth := layout.measure(widths)
	var names []string
	if u.Sized && !u.Dumb {
		names = reportNames(rows, layout.widths[interaction.CatalogListName])
	}
	layout.writeRow(heading, true)
	u.Line(catalogListIndent + u.ReportRule(ruleWidth))
	for i, row := range rows {
		if names != nil {
			row.values[interaction.CatalogListName] = names[i]
		}
		layout.writeRow(row, false)
		if layout.details {
			layout.writeDetails(row)
		}
	}
}

func reportNames(rows []catalogListRow, width int) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = presentation.Display(row.values[interaction.CatalogListName])
	}
	shown := presentation.ClipNames(names, width)
	presentation.ResolveNameConflicts(len(rows), func(i int) string {
		return strings.TrimSpace(shown[i])
	}, func(i int) {
		shown[i], _ = presentation.NumberedName(names[i], width, i, true)
	})
	return shown
}

func (l *catalogListLayout) contentWidths(heading catalogListRow, rows []catalogListRow) [catalogListCLIColumnCount]int {
	var widths [catalogListCLIColumnCount]int
	for _, col := range l.columns {
		width := render.Width(heading.values[col])
		var seen map[string]bool
		if col == interaction.CatalogListName && l.Sized && !l.Dumb {
			seen = make(map[string]bool, len(rows))
		}
		for i, row := range rows {
			value := l.Value(row.values[col])
			if seen != nil {
				key := strings.TrimSpace(value)
				if seen[key] {
					value += fmt.Sprintf(" #%d", i+1)
				}
				seen[key] = true
			}
			width = max(width, render.Width(value))
		}
		widths[col] = width
	}
	return widths
}

func (l *catalogListLayout) measure(widths [catalogListCLIColumnCount]int) int {
	gaps := len(catalogListGap) * (len(l.columns) - 1)
	budget := max(0, l.Width-len(catalogListIndent)-gaps)
	remaining := budget
	nameWidth := widths[interaction.CatalogListName]
	var ideal [catalogListCLIColumnCount]int
	for _, col := range l.columns {
		spec := catalogListCLISpec(col)
		ideal[col] = min(widths[col], spec.Max)
		l.widths[col] = min(ideal[col], spec.Min)
		if col == interaction.CatalogListProbe {
			l.widths[col] = ideal[col]
		}
		remaining -= l.widths[col]
	}
	if remaining < 0 {
		// 空间不足时先保留完整可用性短词，再分配其他列。
		remaining = budget
		for _, col := range l.columns {
			l.widths[col] = 0
		}
		probeWidth := min(ideal[interaction.CatalogListProbe], remaining)
		l.widths[interaction.CatalogListProbe] = probeWidth
		remaining -= probeWidth
		for _, col := range l.columns {
			if col == interaction.CatalogListProbe {
				continue
			}
			width := min(ideal[col], catalogListCLISpec(col).Min, remaining)
			l.widths[col] = width
			remaining -= width
		}
	}
	// 其余余量按列顺序分配。
	for _, col := range l.columns {
		extra := min(ideal[col]-l.widths[col], remaining)
		l.widths[col] += extra
		remaining -= extra
	}
	if l.Sized && l.Width > 120 {
		extra := min(remaining, nameWidth-l.widths[interaction.CatalogListName])
		l.widths[interaction.CatalogListName] += extra
		remaining -= extra
	}
	if l.Sized && !l.Dumb && l.Width > 120 {
		space := min(4, presentation.ColumnSpace(remaining, len(l.columns)))
		for _, col := range l.columns[:len(l.columns)-1] {
			l.widths[col] += space
			remaining -= space
		}
	}
	return gaps + budget - remaining
}

func (l catalogListLayout) writeRow(row catalogListRow, header bool) {
	var line strings.Builder
	if row.mark == "" {
		line.WriteString(catalogListIndent)
	} else {
		line.WriteString(l.Ink(row.mark, presentation.DefaultColor) + " ")
	}
	for i, col := range l.columns {
		width := l.widths[col]
		value := l.Clip(l.Value(row.values[col]), width, !header && col == interaction.CatalogListAPI)
		var role presentation.Role
		switch {
		case header:
			role = presentation.Heading
		case col == interaction.CatalogListName:
			role = presentation.Heading
		case col == interaction.CatalogListProbe:
			role = row.role
		case col == interaction.CatalogListNamespace:
			role = presentation.Focus
		}
		if !header && col == interaction.CatalogListGroup {
			line.WriteString(l.Ink(value, presentation.GroupColor))
		} else {
			line.WriteString(l.Paint(value, role))
		}
		if i < len(l.columns)-1 {
			line.WriteString(strings.Repeat(" ", width-render.Width(value)))
			line.WriteString(catalogListGap)
		}
	}
	l.Line(strings.TrimRight(line.String(), " "))
}

func (l catalogListLayout) writeDetails(row catalogListRow) {
	main := make(map[int]bool, len(l.columns))
	for _, col := range l.columns {
		main[col] = true
	}
	if !main[interaction.CatalogListNamespace] {
		l.writeDetailLine(row, interaction.CatalogListNamespace)
	}
	// 宽屏把次列移到续行时，优先合并为一条紧凑续行。
	if main[interaction.CatalogListAPI] {
		var compact []int
		for _, col := range []int{interaction.CatalogListGroup, interaction.CatalogListTags, catalogListVersion} {
			if !main[col] && row.values[col] != "" {
				compact = append(compact, col)
			}
		}
		if l.writeCompactDetailLine(row, compact) {
			return
		}
	}
	var metadata []int
	for _, col := range []int{interaction.CatalogListGroup, interaction.CatalogListTags} {
		if !main[col] && row.values[col] != "" {
			metadata = append(metadata, col)
		}
	}
	var last []int
	if !main[catalogListVersion] && row.values[catalogListVersion] != "" {
		last = append(last, catalogListVersion)
	}
	if !main[interaction.CatalogListAPI] {
		last = append(last, interaction.CatalogListAPI)
	}
	if l.Sized && !l.Dumb && len(metadata) > 0 && len(last) > 0 && l.writeCompactDetailLine(row, append(metadata, last...)) {
		return
	}
	l.writeDetailLine(row, metadata...)
	l.writeDetailLine(row, last...)
}

func (l catalogListLayout) writeCompactDetailLine(row catalogListRow, cols []int) bool {
	if len(cols) == 0 {
		return true
	}
	indent := catalogListIndent + presentation.Indent
	parts := make([]string, 0, len(cols))
	total := len(indent)
	for i, col := range cols {
		if i > 0 {
			total += len(catalogListGap)
		}
		part := l.Label(catalogListCLISpec(col).Label) + l.LabelGap() + l.Value(row.values[col])
		total += render.Width(part)
		if total > l.Width {
			return false
		}
		parts = append(parts, part)
	}
	l.Line(indent + strings.Join(parts, catalogListGap))
	return true
}

func (l catalogListLayout) writeDetailLine(row catalogListRow, cols ...int) {
	if len(cols) == 0 {
		return
	}
	indent := catalogListIndent + presentation.Indent
	budget := l.Width - len(indent)
	label := func(col int) string { return l.Label(catalogListCLISpec(col).Label) + l.LabelGap() }
	width := func(col int) int { return render.Width(label(col) + l.Value(row.values[col])) }
	format := func(col, limit int) string {
		prefix := label(col)
		return l.Clip(prefix, limit, false) +
			l.Clip(l.Value(row.values[col]), limit-render.Width(prefix), col == interaction.CatalogListAPI)
	}
	left := cols[0]
	if len(cols) == 1 {
		l.Line(indent + format(left, budget))
		return
	}
	right := cols[1]
	leftWidth, rightWidth := width(left), width(right)
	if right == interaction.CatalogListAPI && l.Width < presentation.Narrow && leftWidth+len(catalogListGap)+rightWidth > budget {
		// 窄屏上地址放不下时单独一行，避免挤掉地址的识别部分。
		l.Line(indent + format(left, budget))
		l.Line(indent + format(right, budget))
		return
	}
	budget -= len(catalogListGap)
	if leftWidth+rightWidth > budget {
		// 任一字段较短时，把余量留给另一项。
		leftWidth = min(leftWidth, max(budget/2, budget-rightWidth))
		rightWidth = budget - leftWidth
	}
	l.Line(indent + format(left, leftWidth) + catalogListGap + format(right, rightWidth))
}

// 按完整字素裁剪；地址的省略号放在中间，以保留端口。
func clipCatalogList(value string, width int, middle bool) string {
	return render.Clip(value, width, middle, "…")
}
