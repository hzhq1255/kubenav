package selector

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

type selectorColumn struct {
	label        string
	width, share int
	value        func(environment.Item) string
}

// 宽屏先留足名称和地址的间隔，次要列之间只留一格。
func columnGap(i int) int {
	if i >= 2 {
		return 1
	}
	return selectorColumnGap
}

func server(item environment.Item) string {
	return kube.ServerOrigin(item.Server)
}

func status(item environment.Item, lang i18n.Language) string {
	if item.ConfigProblem != nil {
		return lang.Text(kube.Invalid)
	}
	return ""
}

const (
	selectorAPIWidth  = 96
	selectorMarkerX   = 4
	selectorColumnGap = 2
	selectorNameX     = selectorMarkerX + 1 + selectorColumnGap
)

func (v *selectorView) layout(width int) {
	if width == v.layoutWidth {
		return
	}
	v.layoutWidth = width
	tr := v.lang.Text
	name := selectorColumn{"Name", 20, 3, func(item environment.Item) string { return item.Name }}
	context := selectorColumn{"Context", 14, 3, func(item environment.Item) string { return item.Context }}
	status := selectorColumn{"Status", render.Width(tr(kube.Invalid)), 0, func(item environment.Item) string {
		return status(item, v.lang)
	}}
	hasValue := func(column selectorColumn) bool {
		for _, index := range v.visible {
			if strings.TrimSpace(column.value(v.rows[index])) != "" {
				return true
			}
		}
		return false
	}
	showStatus := hasValue(status)
	budget := width - selectorNameX
	if showStatus {
		budget -= status.width + selectorColumnGap
	}
	columns := []selectorColumn{name}
	switch {
	case width < presentation.Narrow:
		columns[0].width = budget
	case width < selectorAPIWidth:
		nameWidth := 14
		for _, index := range v.visible {
			nameWidth = max(nameWidth, render.Width(selectorValue(v.rows[index].Name)))
		}
		columns[0].width = min(nameWidth, (budget-selectorColumnGap)/2)
		context.width = budget - columns[0].width - selectorColumnGap
		columns = append(columns, context)
	default:
		// 先为长名称和上下文留出辨别空间，再决定是否展示低频列。
		for _, index := range v.visible {
			item := v.rows[index]
			name.width = max(name.width, min(36, render.Width(selectorValue(item.Name))))
			context.width = max(context.width, min(20, render.Width(selectorValue(item.Context))))
		}
		columns[0].width = min(name.width, budget-context.width-25-2*selectorColumnGap)
		columns = append(columns, selectorColumn{"API Server", 25, 5, server}, context)
		remaining := budget + selectorColumnGap
		for _, col := range columns {
			remaining -= max(col.width, render.Width(tr(col.label))) + selectorColumnGap
		}
		for _, col := range []selectorColumn{
			{"Namespace", max(13, render.Width(tr("default (implicit)"))), 2, func(item environment.Item) string { return interaction.SelectorNamespace(item, v.lang) }},
			{"Group", 7, 1, func(item environment.Item) string { return item.Group }},
			{"User", 8, 2, func(item environment.Item) string { return item.User }},
			{"Tags", 8, 1, func(item environment.Item) string { return strings.Join(item.Tags, ", ") }},
		} {
			col.width = max(col.width, render.Width(tr(col.label)))
			if cost := col.width + selectorColumnGap; cost <= remaining && hasValue(col) {
				columns = append(columns, col)
				remaining -= cost
			}
		}
	}
	if showStatus {
		columns = append(columns, status)
	}
	v.columns = columns
	v.cells = make([][]string, len(v.visible))
	v.nameSuffix = make([]string, len(v.visible))
	names := make(map[string]int, len(v.rows))
	for _, item := range v.rows {
		names[selectorValue(item.Name)]++
	}
	for row, index := range v.visible {
		item := v.rows[index]
		cells := make([]string, len(columns))
		for i, col := range columns {
			value := col.value(item)
			if col.label != "Status" {
				value = selectorValue(value)
			}
			cells[i] = value
		}
		v.cells[row] = cells
	}
	if width >= selectorAPIWidth {
		v.fitWideColumns(width-selectorNameX, names)
	}
	original := make([]string, len(v.cells))
	for i, cells := range v.cells {
		original[i] = cells[0]
	}
	clipped := presentation.ClipNames(original, columns[0].width)
	for row, cells := range v.cells {
		for i, col := range columns {
			if i == 0 && names[cells[0]] > 1 {
				index := v.visible[row]
				cells[0], v.nameSuffix[row] = selectorNumberedName(v.rows[index].Name, col.width, index)
				continue
			}
			if i == 0 {
				cells[i] = clipped[row]
			} else {
				cells[i] = render.Clip(cells[i], col.width, col.label == "API Server", "…")
			}
		}
	}
	// 不把焦点、默认标记或不可见字段当成辨别信息。编号用初始位置，
	// 对分页稳定；再检查一次到无冲突，处理名称本身形如「环境 #2」的情况。
	numbered := make([]bool, len(v.visible))
	for {
		seen := make(map[string]int, len(v.cells))
		var changed bool
		for row, cells := range v.cells {
			var keyBuilder strings.Builder
			for _, value := range cells {
				keyBuilder.WriteString(strings.TrimRight(value, " "))
				keyBuilder.WriteByte(0) // 值已净化，不含终端控制字符。
			}
			key := keyBuilder.String()
			if first, ok := seen[key]; ok {
				for _, conflict := range [2]int{first, row} {
					if !numbered[conflict] {
						numbered[conflict], changed = true, true
						index := v.visible[conflict]
						v.cells[conflict][0], v.nameSuffix[conflict] = selectorNumberedName(v.rows[index].Name, columns[0].width, index)
					}
				}
			} else {
				seen[key] = row
			}
		}
		if !changed {
			break
		}
	}
}

// 按整份筛选结果定宽，翻页时不跳列。短列退回空白，长列按权重分享余量。
func (v *selectorView) fitWideColumns(budget int, names map[string]int) {
	want := make([]int, len(v.columns))
	remaining := budget
	for i, col := range v.columns {
		if i > 0 {
			remaining -= columnGap(i - 1)
		}
		want[i] = render.Width(v.lang.Text(col.label))
		for row, cells := range v.cells {
			w := render.Width(cells[i])
			if i == 0 && names[cells[0]] > 1 {
				w += render.Width(fmt.Sprintf(" #%d", v.visible[row]+1))
			}
			want[i] = max(want[i], w)
		}
		v.columns[i].width = min(col.width, want[i])
		remaining -= v.columns[i].width
	}
	for remaining > 0 {
		before := remaining
		for i, col := range v.columns {
			extra := min(remaining, col.share, want[i]-col.width)
			v.columns[i].width += extra
			remaining -= extra
		}
		if remaining == before {
			break
		}
	}
	space := presentation.ColumnSpace(remaining, len(v.columns))
	for i := 0; i < len(v.columns)-1; i++ {
		v.columns[i].width += space
	}
}

func selectorNumberedName(name string, width, index int) (string, string) {
	suffix := fmt.Sprintf(" #%d", index+1)
	return render.Clip(selectorValue(name), width-render.Width(suffix), false, "…") + suffix, suffix
}
