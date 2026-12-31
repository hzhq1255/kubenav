package ls

import (
	"fmt"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

const (
	catalogListIndent = "  "
	catalogListGap    = "  "
)

const (
	catalogListVersion        = interaction.CatalogListColumnCount // CLI 的历史版本列不进入 TUI 目录。
	catalogListCLIColumnCount = catalogListVersion + 1
)

func catalogListCLISpec(col int) interaction.CatalogListColumnSpec {
	switch col {
	case interaction.CatalogListProbe:
		return interaction.CatalogListColumnSpec{Label: "Availability", Min: 12, Max: 44}
	case catalogListVersion:
		return interaction.CatalogListColumnSpec{Label: "Kubernetes version", Min: 18, Max: 28}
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

func catalogListColumnsFit(lang i18n.Language, columns []int, rows []catalogListRow, width int) bool {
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
		requested := min(valueWidth, spec.Max)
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
		label, role := catalogListStatus(item, now, lang)
		row := catalogListRow{
			values: [catalogListCLIColumnCount]string{
				interaction.CatalogListName:      item.Name,
				interaction.CatalogListNamespace: interaction.SelectorNamespace(item, lang),
				interaction.CatalogListProbe:     label,
				interaction.CatalogListGroup:     item.Group,
				interaction.CatalogListTags:      strings.Join(item.Tags, ", "),
				catalogListVersion:               item.Probe.Version,
				interaction.CatalogListAPI:       kube.ServerOrigin(item.Server),
			},
			mark: interaction.CurrentMark(item.ID, defaultID), role: role,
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
	var marked, hasGroup, hasTags, hasVersion bool
	for _, row := range rows {
		marked = marked || row.mark != ""
		hasGroup = hasGroup || row.values[interaction.CatalogListGroup] != ""
		hasTags = hasTags || row.values[interaction.CatalogListTags] != ""
		hasVersion = hasVersion || row.values[catalogListVersion] != ""
	}
	wide := u.Width >= presentation.Wide
	layout.details = !wide
	if wide {
		base := []int{interaction.CatalogListName, interaction.CatalogListNamespace, interaction.CatalogListProbe}
		var optional []int
		if hasGroup {
			optional = append(optional, interaction.CatalogListGroup)
		}
		if hasTags {
			optional = append(optional, interaction.CatalogListTags)
		}
		if hasVersion {
			optional = append(optional, catalogListVersion)
		}
		columns := append(append([]int{}, base...), optional...)
		columns = append(columns, interaction.CatalogListAPI)
		if len(optional) > 0 && !catalogListColumnsFit(lang, columns, rows, u.Width) {
			// 次列不能完整同排时移到续行，优先保留名称和地址。
			layout.columns = append(base, interaction.CatalogListAPI)
			layout.details = true
		} else {
			layout.columns = columns
		}
	}
	var heading catalogListRow
	for _, col := range layout.columns {
		heading.values[col] = catalogListHeadingText(lang, col)
	}
	u.ReportHeading(fmt.Sprintf(lang.Text("Managed entries  %d"), len(rows)))
	ruleWidth := layout.measure(heading, rows)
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
	u.Line("")
	if marked {
		u.Note(lang.Text("* = global default"), presentation.Plain)
	}
	u.Note(lang.Text("Availability is based on probes from the past 24 hours."), presentation.Plain)
	u.Note(lang.Text("Run kubenav probe NAME|ID for details."), presentation.Plain)
}

func reportNames(rows []catalogListRow, width int) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = presentation.Display(row.values[interaction.CatalogListName])
	}
	shown := presentation.ClipNames(names, width)
	// 编号也可能与原名相同，直至没有新的冲突才停止。
	numbered := make([]bool, len(rows))
	for {
		count := make(map[string]int, len(rows))
		for _, name := range shown {
			count[strings.TrimSpace(name)]++
		}
		changed := false
		for i, name := range shown {
			if !numbered[i] && count[strings.TrimSpace(name)] > 1 {
				tag := fmt.Sprintf(" #%d", i+1)
				shown[i] = render.Clip(names[i], width-render.Width(tag), true, "…") + tag
				numbered[i], changed = true, true
			}
		}
		if !changed {
			return shown
		}
	}
}

// catalogListStatus 以当前可用性为主，同时保留可核对的具体原因。
// 探测历史存在但当前不可判定时，明确标为「上次」，不把历史当作当前健康。
func catalogListStatus(item environment.Item, now time.Time, lang i18n.Language) (string, presentation.Role) {
	if item.ConfigProblem != nil {
		return lang.Text(kube.Invalid), interaction.CatalogListStatusRole(kube.Invalid)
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
			return lang.Text(status), interaction.CatalogListStatusRole(status)
		}
		return lang.Text("unavailable"), presentation.Failure
	default:
		if status := item.Probe.Status; status != "" && status != "not probed" {
			// 已知整体失败但服务端点曾可用，说明上次失败在身份认证；
			// 旧库没有整体结论时才直接沿用历史服务状态。
			if item.Probe.Outcome == model.ProbeFailed && status == kube.Available {
				status = kube.Authentication
			}
			return fmt.Sprintf(lang.Text("last: %s"), lang.Text(status)), interaction.CatalogListStatusRole(status)
		}
		return lang.Text("unknown"), presentation.Plain
	}
}

func (l *catalogListLayout) measure(heading catalogListRow, rows []catalogListRow) int {
	gaps := len(catalogListGap) * (len(l.columns) - 1)
	budget := max(0, l.Width-len(catalogListIndent)-gaps)
	remaining := budget
	nameWidth := 0
	var ideal [catalogListCLIColumnCount]int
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
		spec := catalogListCLISpec(col)
		ideal[col] = min(width, spec.Max)
		if col == interaction.CatalogListName {
			nameWidth = width
		}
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
