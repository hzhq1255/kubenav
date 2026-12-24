package terminal

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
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
	role   uiRole
}

type catalogListLayout struct {
	cliUI
	columns []int
	widths  [catalogListColumnCount]int
}

func writeCatalogList(out io.Writer, lang language, defaultID string, items []directory.Item) {
	writeCatalogListAt(out, lang, defaultID, items, time.Now())
}

func writeCatalogListAt(out io.Writer, lang language, defaultID string, items []directory.Item, now time.Time) {
	u := newCLIUI(out, lang)
	if len(items) == 0 {
		u.note(lang.text("No matching contexts. Change the query or filters."), uiPlain)
		return
	}
	layout := catalogListLayout{cliUI: u, columns: []int{catalogListName, catalogListProbe}}
	var heading catalogListRow
	for _, col := range []int{catalogListName, catalogListGroup, catalogListTags} {
		heading.values[col] = strings.ToUpper(lang.text(catalogListColumns[col].label))
	}
	heading.values[catalogListProbe] = strings.ToUpper(lang.text("Availability"))
	rows := make([]catalogListRow, 0, len(items))
	var marked, hasGroup, hasTags bool
	for _, item := range items {
		label, role := catalogListAvailability(item.Availability(now))
		row := catalogListRow{
			values: catalogListValues{
				catalogListName:  item.Name,
				catalogListProbe: lang.text(label),
				catalogListGroup: item.Group,
				catalogListTags:  strings.Join(item.Tags, ", "),
			},
			mark: currentMark(item.ID, defaultID), role: role,
		}
		for i, value := range row.values {
			row.values[i] = display(strings.TrimSpace(value))
		}
		marked = marked || row.mark != ""
		hasGroup = hasGroup || row.values[catalogListGroup] != ""
		hasTags = hasTags || row.values[catalogListTags] != ""
		rows = append(rows, row)
	}
	wide := u.width >= uiWide
	if wide {
		if hasGroup {
			layout.columns = append(layout.columns, catalogListGroup)
		}
		if hasTags {
			layout.columns = append(layout.columns, catalogListTags)
		}
	}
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
	u.note(lang.text("Availability is based on probes from the past 24 hours."), uiPlain)
	u.note(lang.text("Run kubenav probe NAME|ID for details."), uiPlain)
}

func catalogListAvailability(outcome catalog.ProbeOutcome) (string, uiRole) {
	switch outcome {
	case catalog.ProbePassed:
		return "available", uiSuccess
	case catalog.ProbeFailed:
		return "unavailable", uiFailure
	default:
		return "unknown", uiPlain
	}
}

func (l *catalogListLayout) measure(heading catalogListRow, rows []catalogListRow) int {
	gaps := len(catalogListGap) * (len(l.columns) - 1)
	budget := max(0, l.width-len(catalogListIndent)-gaps)
	remaining := budget
	var ideal [catalogListColumnCount]int
	for _, col := range l.columns {
		width := cellWidth(heading.values[col])
		for _, row := range rows {
			width = max(width, cellWidth(l.value(row.values[col])))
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
	// 空间有限时先补足可用性和名称，再扩展分组与标签。
	for _, col := range []int{catalogListProbe, catalogListName, catalogListGroup, catalogListTags} {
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
		value := l.clip(l.value(row.values[col]), width, false)
		var role uiRole
		switch {
		case header:
			role = uiHeading
		case col == catalogListName:
			role = uiHeading
		case col == catalogListProbe:
			role = row.role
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
	var fields []string
	for _, col := range []int{catalogListGroup, catalogListTags} {
		if value := row.values[col]; value != "" {
			label := l.label(catalogListColumns[col].label) + l.labelGap()
			fields = append(fields, label+value)
		}
	}
	switch len(fields) {
	case 1:
		fmt.Fprintln(l.out, indent+l.clip(fields[0], budget, false))
	case 2:
		budget -= len(catalogListGap)
		leftWidth, rightWidth := cellWidth(fields[0]), cellWidth(fields[1])
		if leftWidth+rightWidth > budget {
			// 任一字段较短时，把余量留给另一项；长分组不挤掉标签。
			leftWidth = min(leftWidth, max(budget/2, budget-rightWidth))
			rightWidth = budget - leftWidth
		}
		fmt.Fprintln(l.out, indent+l.clip(fields[0], leftWidth, false)+catalogListGap+l.clip(fields[1], rightWidth, false))
	}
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
