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

const (
	catalogListVersion        = catalogListColumnCount // CLI 的历史版本列不进入 TUI 目录。
	catalogListCLIColumnCount = catalogListVersion + 1
)

type catalogListColumnSpec struct {
	label    string
	min, max int
}

var catalogListColumns = [catalogListColumnCount]catalogListColumnSpec{
	catalogListName:      {"Name", 14, 28},
	catalogListNamespace: {"Namespace", 10, 20},
	catalogListProbe:     {"Status", 17, 36},
	catalogListAPI:       {"API Server", 24, 56},
	catalogListGroup:     {"Group", 8, 18},
	catalogListTags:      {"Tags", 10, 28},
}

func catalogListCLISpec(col int) catalogListColumnSpec {
	switch col {
	case catalogListProbe:
		return catalogListColumnSpec{"Availability", 12, 36}
	case catalogListVersion:
		return catalogListColumnSpec{"Kubernetes version", 18, 28}
	default:
		return catalogListColumns[col]
	}
}

type catalogListValues [catalogListColumnCount]string

type catalogListRow struct {
	values [catalogListCLIColumnCount]string
	mark   string
	role   uiRole
}

type catalogListLayout struct {
	cliUI
	columns []int
	widths  [catalogListCLIColumnCount]int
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
	layout := catalogListLayout{cliUI: u, columns: []int{catalogListName, catalogListNamespace, catalogListProbe}}
	if u.width < uiNarrow {
		layout.columns = []int{catalogListName, catalogListProbe}
	}
	rows := make([]catalogListRow, 0, len(items))
	var marked, hasGroup, hasTags bool
	for _, item := range items {
		label, role := catalogListAvailability(item.Availability(now))
		row := catalogListRow{
			values: [catalogListCLIColumnCount]string{
				catalogListName:      item.Name,
				catalogListNamespace: selectorNamespace(item, lang),
				catalogListProbe:     lang.text(label),
				catalogListGroup:     item.Group,
				catalogListTags:      strings.Join(item.Tags, ", "),
				catalogListVersion:   item.Probe.Version,
				catalogListAPI:       kube.ServerOrigin(item.Server),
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
		layout.columns = append(layout.columns, catalogListVersion, catalogListAPI)
	}
	var heading catalogListRow
	for _, col := range layout.columns {
		label := lang.text(catalogListCLISpec(col).label)
		if lang == english {
			label = strings.ToUpper(label)
		}
		heading.values[col] = label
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
	var ideal [catalogListCLIColumnCount]int
	for _, col := range l.columns {
		width := cellWidth(heading.values[col])
		for _, row := range rows {
			width = max(width, cellWidth(l.value(row.values[col])))
		}
		spec := catalogListCLISpec(col)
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
		// 均分可能压缩可用性列，先用余量恢复它。
		extra := min(ideal[catalogListProbe]-l.widths[catalogListProbe], remaining)
		l.widths[catalogListProbe] += extra
		remaining -= extra
	}
	// 其余余量按列顺序分配。
	for _, col := range l.columns {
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
		value := l.clip(l.value(row.values[col]), width, !header && col == catalogListAPI)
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
	if l.width < uiNarrow {
		l.writeDetailLine(row, catalogListNamespace)
	}
	var metadata []int
	for _, col := range []int{catalogListGroup, catalogListTags} {
		if row.values[col] != "" {
			metadata = append(metadata, col)
		}
	}
	l.writeDetailLine(row, metadata...)
	l.writeDetailLine(row, catalogListVersion, catalogListAPI)
}

func (l catalogListLayout) writeDetailLine(row catalogListRow, cols ...int) {
	if len(cols) == 0 {
		return
	}
	indent := catalogListIndent + uiIndent
	budget := l.width - len(indent)
	label := func(col int) string { return l.label(catalogListCLISpec(col).label) + l.labelGap() }
	width := func(col int) int { return cellWidth(label(col) + l.value(row.values[col])) }
	format := func(col, limit int) string {
		prefix := label(col)
		return l.clip(prefix, limit, false) +
			l.clip(l.value(row.values[col]), limit-cellWidth(prefix), col == catalogListAPI)
	}
	left := cols[0]
	if len(cols) == 1 {
		fmt.Fprintln(l.out, indent+format(left, budget))
		return
	}
	right := cols[1]
	leftWidth, rightWidth := width(left), width(right)
	if right == catalogListAPI && l.width < uiNarrow && leftWidth+len(catalogListGap)+rightWidth > budget {
		// 窄屏上地址放不下时单独一行，避免挤掉地址的识别部分。
		fmt.Fprintln(l.out, indent+format(left, budget))
		fmt.Fprintln(l.out, indent+format(right, budget))
		return
	}
	budget -= len(catalogListGap)
	if leftWidth+rightWidth > budget {
		// 任一字段较短时，把余量留给另一项。
		leftWidth = min(leftWidth, max(budget/2, budget-rightWidth))
		rightWidth = budget - leftWidth
	}
	fmt.Fprintln(l.out, indent+format(left, leftWidth)+catalogListGap+format(right, rightWidth))
}

func catalogListStatusRole(status string) uiRole {
	switch status {
	case kube.ExternalAuth, kube.Forbidden, kube.Unverified:
		return uiWarning
	default:
		return serviceRole(status)
	}
}

// 按完整字素裁剪；地址的省略号放在中间，以保留端口。
func clipCatalogList(value string, width int, middle bool) string {
	return clipCells(value, width, middle, "…")
}
