package terminal

import (
	"fmt"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/kube"
)

const (
	catalogListIndent = "  "
	catalogListGap    = "  "
)

const (
	catalogListName = iota
	catalogListNamespace
	catalogListProbe
	catalogListAPI
	catalogListGroup
	catalogListTags
	catalogListColumnCount
)

var catalogListColumns = [catalogListColumnCount]struct {
	label    string
	min, max int
}{
	catalogListName:      {"Name", 14, 28},
	catalogListNamespace: {"Namespace", 10, 20},
	catalogListProbe:     {"Status", 17, 36},
	catalogListAPI:       {"API Server", 28, 56},
	catalogListGroup:     {"Group", 8, 18},
	catalogListTags:      {"Tags", 10, 28},
}

type catalogListValues [catalogListColumnCount]string

type catalogListRow struct {
	values catalogListValues
	mark   string
	status string
}

type catalogListLayout struct {
	cliUI
	columns []int
	widths  [catalogListColumnCount]int
}

func writeCatalogList(out io.Writer, lang language, defaultID string, items []directory.Item) {
	u := newCLIUI(out, lang)
	if len(items) == 0 {
		u.note(lang.text("No matching contexts. Change the query or filters."), uiPlain)
		return
	}
	layout := catalogListLayout{cliUI: u}
	columns := []int{catalogListName, catalogListNamespace, catalogListProbe}
	if u.width < uiNarrow {
		columns = []int{catalogListName, catalogListProbe}
	}
	var heading catalogListRow
	for i, column := range catalogListColumns {
		heading.values[i] = strings.ToUpper(lang.text(column.label))
	}
	rows := make([]catalogListRow, 0, len(items))
	var marked, hasAPI, hasGroup, hasTags bool
	for _, item := range items {
		status := item.Status()
		probe := lang.text(status)
		if item.ConfigProblem == nil && item.Probe.Version != "" {
			probe += " · " + item.Probe.Version
		}
		row := catalogListRow{
			values: catalogListValues{
				item.Name, selectorNamespace(item, lang), probe, item.Server, item.Group, strings.Join(item.Tags, ", "),
			},
			mark: currentMark(item.ID, defaultID), status: status,
		}
		for i, value := range row.values {
			row.values[i] = display(strings.TrimSpace(value))
		}
		marked = marked || row.mark != ""
		hasAPI = hasAPI || row.values[catalogListAPI] != ""
		hasGroup = hasGroup || row.values[catalogListGroup] != ""
		hasTags = hasTags || row.values[catalogListTags] != ""
		rows = append(rows, row)
	}
	wide := u.width >= uiWide
	if wide {
		if hasAPI {
			columns = append(columns, catalogListAPI)
		}
		if hasGroup {
			columns = append(columns, catalogListGroup)
		}
		if hasTags {
			columns = append(columns, catalogListTags)
		}
	}
	layout.columns = columns
	u.heading(fmt.Sprintf(lang.text("Managed entries  %d"), len(rows)))
	ruleWidth := layout.measure(heading, rows)
	layout.writeRow(heading, true)
	rule := "─"
	if u.dumb {
		rule = "-"
	}
	fmt.Fprintln(out, catalogListIndent+u.paint(strings.Repeat(rule, ruleWidth), uiDecoration))
	for _, row := range rows {
		layout.writeRow(row, false)
		if !wide {
			layout.writeDetails(row)
		}
	}
	fmt.Fprintln(out)
	if marked {
		u.note(lang.text("* = global default"), uiPlain)
	}
	u.note(lang.text("Probe results are historical."), uiPlain)
}

func (l *catalogListLayout) measure(heading catalogListRow, rows []catalogListRow) int {
	gaps := len(catalogListGap) * (len(l.columns) - 1)
	budget := max(0, l.width-len(catalogListIndent)-gaps)
	remaining := budget
	var ideal [catalogListColumnCount]int
	for _, col := range l.columns {
		width := cellWidth(heading.values[col])
		for _, row := range rows {
			width = max(width, cellWidth(row.values[col]))
		}
		spec := catalogListColumns[col]
		ideal[col] = min(width, spec.max)
		l.widths[col] = min(ideal[col], spec.min)
		if col == catalogListProbe {
			l.widths[col] = ideal[col]
		}
		remaining -= l.widths[col]
	}
	if remaining < 0 {
		remaining = budget
		for _, col := range l.columns {
			l.widths[col] = min(l.widths[col], budget/len(l.columns))
			remaining -= l.widths[col]
		}
	}
	// 空间有限时先补足状态和名称，再扩展地址、命名空间与元数据。
	for _, col := range []int{catalogListProbe, catalogListName, catalogListAPI, catalogListNamespace, catalogListGroup, catalogListTags} {
		extra := min(ideal[col]-l.widths[col], remaining)
		l.widths[col] += extra
		remaining -= extra
	}
	return gaps + budget - remaining
}

func (l catalogListLayout) writeRow(row catalogListRow, header bool) {
	var line strings.Builder
	if row.mark == "" {
		line.WriteString(catalogListIndent)
	} else {
		line.WriteString(l.paint(row.mark, uiHeading) + " ")
	}
	for i, col := range l.columns {
		width := l.widths[col]
		value := l.clip(l.value(row.values[col]), width, col == catalogListAPI)
		var role uiRole
		switch {
		case header:
			role = uiHeading
		case col == catalogListName:
			role = uiHeading
		case col == catalogListProbe:
			role = catalogListStatusRole(row.status)
		}
		line.WriteString(l.paint(value, role))
		if i < len(l.columns)-1 {
			line.WriteString(strings.Repeat(" ", width-cellWidth(value)))
			line.WriteString(catalogListGap)
		}
	}
	fmt.Fprintln(l.out, strings.TrimRight(line.String(), " "))
}

func (l catalogListLayout) writeDetails(row catalogListRow) {
	indent := catalogListIndent + uiIndent
	budget := l.width - len(indent)
	if l.width < uiNarrow {
		l.fields(indent, field("Namespace", row.values[catalogListNamespace]))
	}
	api := l.value(row.values[catalogListAPI])
	label := func(col int) string { return l.label(catalogListColumns[col].label) + l.labelGap() }
	format := func(col int, value string, width int) string {
		prefix := label(col)
		return l.clip(prefix, width, false) +
			l.clip(value, width-cellWidth(prefix), col == catalogListAPI)
	}
	apiWidth := cellWidth(label(catalogListAPI) + api)
	var metaCols []int
	var metaWidth int
	for _, col := range []int{catalogListGroup, catalogListTags} {
		if value := row.values[col]; value != "" {
			metaCols = append(metaCols, col)
			metaWidth += len(catalogListGap) + cellWidth(label(col)+value)
		}
	}
	if len(metaCols) == 0 {
		fmt.Fprintln(l.out, indent+format(catalogListAPI, api, budget))
		return
	}

	prefix := indent
	if apiWidth+metaWidth <= budget {
		prefix += format(catalogListAPI, api, apiWidth) + catalogListGap
		budget -= apiWidth + len(catalogListGap)
	} else {
		fmt.Fprintln(l.out, indent+format(catalogListAPI, api, budget))
	}
	left := metaCols[0]
	if len(metaCols) == 1 {
		fmt.Fprintln(l.out, prefix+format(left, row.values[left], budget))
		return
	}
	right := metaCols[1]
	budget -= len(catalogListGap)
	leftWidth := cellWidth(label(left) + row.values[left])
	rightWidth := cellWidth(label(right) + row.values[right])
	if leftWidth+rightWidth > budget {
		// 任一字段较短时，把余量留给另一项；长分组不挤掉标签。
		leftWidth = min(leftWidth, max(budget/2, budget-rightWidth))
		rightWidth = budget - leftWidth
	}
	fmt.Fprintln(l.out, prefix+format(left, row.values[left], leftWidth)+catalogListGap+format(right, row.values[right], rightWidth))
}

func catalogListStatusRole(status string) uiRole {
	switch status {
	case kube.ExternalAuth, kube.Forbidden, kube.Unverified:
		return uiWarning
	default:
		return serviceRole(status)
	}
}

// 按完整字素裁剪；地址的省略号放在中间，以保留端口或路径末尾。
func clipCatalogList(value string, width int, middle bool) string {
	return clipCells(value, width, middle, "…")
}
