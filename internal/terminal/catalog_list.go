package terminal

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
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
		return catalogListColumnSpec{"Availability", 12, 44}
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
	role   presentation.Role
}

type catalogListLayout struct {
	cliUI
	columns []int
	widths  [catalogListCLIColumnCount]int
	details bool
}

func catalogListHeadingText(lang locale.Language, col int) string {
	label := lang.Text(catalogListCLISpec(col).label)
	if lang == locale.English {
		label = strings.ToUpper(label)
	}
	return label
}

func catalogListColumnsFit(lang locale.Language, columns []int, rows []catalogListRow, width int) bool {
	budget := width - len(catalogListIndent) - len(catalogListGap)*(len(columns)-1)
	total := 0
	for _, col := range columns {
		valueWidth := render.Width(catalogListHeadingText(lang, col))
		for _, row := range rows {
			value := row.values[col]
			if value == "" {
				value = "—"
			}
			valueWidth = max(valueWidth, render.Width(value))
		}
		spec := catalogListCLISpec(col)
		requested := min(valueWidth, spec.max)
		if col == catalogListAPI {
			// 宽屏可中截地址，只需预留最小预算；名称和其他列仍按完整宽度判断。
			requested = min(requested, spec.min)
		}
		total += requested
	}
	return total <= budget
}

func writeCatalogList(out io.Writer, lang locale.Language, defaultID string, items []environment.Item) {
	writeCatalogListAt(out, lang, defaultID, items, time.Now())
}

func writeCatalogListAt(out io.Writer, lang locale.Language, defaultID string, items []environment.Item, now time.Time) {
	u := newCLIUI(out, lang)
	if len(items) == 0 {
		u.note(lang.Text("No matching contexts. Change the query or filters."), presentation.Plain)
		return
	}
	layout := catalogListLayout{cliUI: u, columns: []int{catalogListName, catalogListNamespace, catalogListProbe}}
	if u.width < presentation.Narrow {
		layout.columns = []int{catalogListName, catalogListProbe}
	}
	rows := make([]catalogListRow, 0, len(items))
	var marked, hasGroup, hasTags, hasVersion bool
	for _, item := range items {
		label, role := catalogListStatus(item, now, lang)
		row := catalogListRow{
			values: [catalogListCLIColumnCount]string{
				catalogListName:      item.Name,
				catalogListNamespace: selectorNamespace(item, lang),
				catalogListProbe:     label,
				catalogListGroup:     item.Group,
				catalogListTags:      strings.Join(item.Tags, ", "),
				catalogListVersion:   item.Probe.Version,
				catalogListAPI:       kube.ServerOrigin(item.Server),
			},
			mark: currentMark(item.ID, defaultID), role: role,
		}
		for i, value := range row.values {
			row.values[i] = presentation.Display(strings.TrimSpace(value))
		}
		marked = marked || row.mark != ""
		hasGroup = hasGroup || row.values[catalogListGroup] != ""
		hasTags = hasTags || row.values[catalogListTags] != ""
		hasVersion = hasVersion || row.values[catalogListVersion] != ""
		rows = append(rows, row)
	}
	wide := u.width >= presentation.Wide
	layout.details = !wide
	if wide {
		base := []int{catalogListName, catalogListNamespace, catalogListProbe}
		var optional []int
		if hasGroup {
			optional = append(optional, catalogListGroup)
		}
		if hasTags {
			optional = append(optional, catalogListTags)
		}
		if hasVersion {
			optional = append(optional, catalogListVersion)
		}
		columns := append(append([]int{}, base...), optional...)
		columns = append(columns, catalogListAPI)
		if len(optional) > 0 && !catalogListColumnsFit(lang, columns, rows, u.width) {
			// 次列不能完整同排时移到续行，优先保留名称和地址。
			layout.columns = append(base, catalogListAPI)
			layout.details = true
		} else {
			layout.columns = columns
		}
	}
	var heading catalogListRow
	for _, col := range layout.columns {
		heading.values[col] = catalogListHeadingText(lang, col)
	}
	u.heading(fmt.Sprintf(lang.Text("Managed entries  %d"), len(rows)))
	ruleWidth := layout.measure(heading, rows)
	layout.writeRow(heading, true)
	rule := "─"
	if u.dumb {
		rule = "-"
	}
	fmt.Fprintln(out, catalogListIndent+u.paint(strings.Repeat(rule, ruleWidth), presentation.Decoration))
	for _, row := range rows {
		layout.writeRow(row, false)
		if layout.details {
			layout.writeDetails(row)
		}
	}
	fmt.Fprintln(out)
	if marked {
		u.note(lang.Text("* = global default"), presentation.Plain)
	}
	u.note(lang.Text("Availability is based on probes from the past 24 hours."), presentation.Plain)
	u.note(lang.Text("Run kubenav probe NAME|ID for details."), presentation.Plain)
}

// catalogListStatus 以当前可用性为主，同时保留可核对的具体原因。
// 探测历史存在但当前不可判定时，明确标为「上次」，不把历史当作当前健康。
func catalogListStatus(item environment.Item, now time.Time, lang locale.Language) (string, presentation.Role) {
	if item.ConfigProblem != nil {
		return lang.Text(kube.Invalid), catalogListStatusRole(kube.Invalid)
	}
	switch item.Availability(now) {
	case model.ProbePassed:
		return lang.Text(kube.Available), presentation.Success
	case model.ProbeFailed:
		status := item.Probe.Status
		if status == kube.Available {
			// 整体失败而服务端点可用时，失败原因是身份认证。
			status = kube.Authentication
		}
		if status != "" && status != "not probed" {
			return lang.Text(status), catalogListStatusRole(status)
		}
		return lang.Text("unavailable"), presentation.Failure
	default:
		if status := item.Probe.Status; status != "" && status != "not probed" {
			// 已知整体失败但服务端点曾可用，说明上次失败在身份认证；
			// 旧库没有整体结论时才直接沿用历史服务状态。
			if item.Probe.Outcome == model.ProbeFailed && status == kube.Available {
				status = kube.Authentication
			}
			return fmt.Sprintf(lang.Text("last: %s"), lang.Text(status)), catalogListStatusRole(status)
		}
		return lang.Text("unknown"), presentation.Plain
	}
}

func (l *catalogListLayout) measure(heading catalogListRow, rows []catalogListRow) int {
	gaps := len(catalogListGap) * (len(l.columns) - 1)
	budget := max(0, l.width-len(catalogListIndent)-gaps)
	remaining := budget
	var ideal [catalogListCLIColumnCount]int
	for _, col := range l.columns {
		width := render.Width(heading.values[col])
		for _, row := range rows {
			width = max(width, render.Width(l.value(row.values[col])))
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
		// 空间不足时先保留完整可用性短词，再分配其他列。
		remaining = budget
		for _, col := range l.columns {
			l.widths[col] = 0
		}
		probeWidth := min(ideal[catalogListProbe], remaining)
		l.widths[catalogListProbe] = probeWidth
		remaining -= probeWidth
		for _, col := range l.columns {
			if col == catalogListProbe {
				continue
			}
			width := min(ideal[col], catalogListCLISpec(col).min, remaining)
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
	return gaps + budget - remaining
}

func (l catalogListLayout) writeRow(row catalogListRow, header bool) {
	var line strings.Builder
	if row.mark == "" {
		line.WriteString(catalogListIndent)
	} else {
		line.WriteString(l.paint(row.mark, presentation.Heading) + " ")
	}
	for i, col := range l.columns {
		width := l.widths[col]
		value := l.clip(l.value(row.values[col]), width, !header && col == catalogListAPI)
		var role presentation.Role
		switch {
		case header:
			role = presentation.Heading
		case col == catalogListName:
			role = presentation.Heading
		case col == catalogListProbe:
			role = row.role
		}
		line.WriteString(l.paint(value, role))
		if i < len(l.columns)-1 {
			line.WriteString(strings.Repeat(" ", width-render.Width(value)))
			line.WriteString(catalogListGap)
		}
	}
	fmt.Fprintln(l.out, strings.TrimRight(line.String(), " "))
}

func (l catalogListLayout) writeDetails(row catalogListRow) {
	main := make(map[int]bool, len(l.columns))
	for _, col := range l.columns {
		main[col] = true
	}
	if !main[catalogListNamespace] {
		l.writeDetailLine(row, catalogListNamespace)
	}
	// 宽屏把次列移到续行时，优先合并为一条紧凑续行。
	if main[catalogListAPI] {
		var compact []int
		for _, col := range []int{catalogListGroup, catalogListTags, catalogListVersion} {
			if !main[col] && row.values[col] != "" {
				compact = append(compact, col)
			}
		}
		if l.writeCompactDetailLine(row, compact) {
			return
		}
	}
	var metadata []int
	for _, col := range []int{catalogListGroup, catalogListTags} {
		if !main[col] && row.values[col] != "" {
			metadata = append(metadata, col)
		}
	}
	l.writeDetailLine(row, metadata...)
	var last []int
	if !main[catalogListVersion] && row.values[catalogListVersion] != "" {
		last = append(last, catalogListVersion)
	}
	if !main[catalogListAPI] {
		last = append(last, catalogListAPI)
	}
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
		part := l.label(catalogListCLISpec(col).label) + l.labelGap() + l.value(row.values[col])
		total += render.Width(part)
		if total > l.width {
			return false
		}
		parts = append(parts, part)
	}
	fmt.Fprintln(l.out, indent+strings.Join(parts, catalogListGap))
	return true
}

func (l catalogListLayout) writeDetailLine(row catalogListRow, cols ...int) {
	if len(cols) == 0 {
		return
	}
	indent := catalogListIndent + presentation.Indent
	budget := l.width - len(indent)
	label := func(col int) string { return l.label(catalogListCLISpec(col).label) + l.labelGap() }
	width := func(col int) int { return render.Width(label(col) + l.value(row.values[col])) }
	format := func(col, limit int) string {
		prefix := label(col)
		return l.clip(prefix, limit, false) +
			l.clip(l.value(row.values[col]), limit-render.Width(prefix), col == catalogListAPI)
	}
	left := cols[0]
	if len(cols) == 1 {
		fmt.Fprintln(l.out, indent+format(left, budget))
		return
	}
	right := cols[1]
	leftWidth, rightWidth := width(left), width(right)
	if right == catalogListAPI && l.width < presentation.Narrow && leftWidth+len(catalogListGap)+rightWidth > budget {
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

func catalogListStatusRole(status string) presentation.Role {
	switch status {
	case kube.ExternalAuth, kube.Forbidden, kube.Unverified:
		return presentation.Warning
	default:
		return serviceRole(status)
	}
}

// 按完整字素裁剪；地址的省略号放在中间，以保留端口。
func clipCatalogList(value string, width int, middle bool) string {
	return render.Clip(value, width, middle, "…")
}
