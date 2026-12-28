package terminal

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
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

func selectorServer(item environment.Item) string {
	return kube.ServerOrigin(item.Server)
}

func selectorStatus(item environment.Item, lang locale.Language) string {
	if item.ConfigProblem != nil {
		return lang.Text(kube.Invalid)
	}
	return ""
}

const (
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
	context := selectorColumn{"Context", 17, 3, func(item environment.Item) string { return item.Context }}
	status := selectorColumn{"Status", render.Width(tr(kube.Invalid)), 0, func(item environment.Item) string {
		return selectorStatus(item, v.lang)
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
	case width < presentation.Wide:
		nameWidth := 14
		for _, index := range v.visible {
			nameWidth = max(nameWidth, render.Width(selectorValue(v.rows[index].Name)))
		}
		columns[0].width = min(nameWidth, (budget-selectorColumnGap)/2)
		context.width = budget - columns[0].width - selectorColumnGap
		columns = append(columns, context)
	default:
		columns = append(columns, selectorColumn{"API Server", 32, 5, selectorServer}, context)
		remaining := budget + selectorColumnGap
		for _, col := range columns {
			remaining -= max(col.width, render.Width(tr(col.label))) + selectorColumnGap
		}
		for _, col := range []selectorColumn{
			{"Namespace", max(13, render.Width(tr("default (implicit)"))), 2, func(item environment.Item) string { return interaction.SelectorNamespace(item, v.lang) }},
			{"User", 14, 2, func(item environment.Item) string { return item.User }},
			{"Group", 11, 1, func(item environment.Item) string { return item.Group }},
			{"Tags", 12, 1, func(item environment.Item) string { return strings.Join(item.Tags, ", ") }},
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
	if width >= presentation.Wide {
		v.fitWideColumns(width-selectorNameX, names)
	}
	for row, cells := range v.cells {
		for i, col := range columns {
			if i == 0 && names[cells[0]] > 1 {
				index := v.visible[row]
				cells[0] = selectorNumberedName(v.rows[index].Name, col.width, index)
				continue
			}
			cells[i] = render.Clip(cells[i], col.width, col.label == "API Server", "…")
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
						v.cells[conflict][0] = selectorNumberedName(v.rows[index].Name, columns[0].width, index)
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
	remaining := budget - (len(v.columns)-1)*selectorColumnGap
	for i, col := range v.columns {
		want[i] = max(10, render.Width(v.lang.Text(col.label)))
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
}

func selectorNumberedName(name string, width, index int) string {
	suffix := fmt.Sprintf(" #%d", index+1)
	return render.Clip(selectorValue(name), width-render.Width(suffix), false, "…") + suffix
}
