package view

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (u UI) sectionHeading(index int, label string) {
	number := fmt.Sprintf("%02d  ", index)
	width := render.Width(number + label)
	if width > u.Width {
		u.Heading(label)
		return
	}
	line := u.Ink(number, presentation.GroupColor) + u.Paint(label, presentation.Heading)
	if rest := min(96, u.Width) - width - 2; rest >= 5 {
		line += "  " + u.ReportRule(rest)
	}
	u.Line(line)
}

// ReportHeading 只为有尺寸的终端加品牌，保留行式回退和管道文本。
func (u UI) ReportHeading(title string) {
	title = presentation.Display(title)
	const brand = "◆ KubeNav"
	if !u.Sized || u.Dumb || render.Width(brand+" / "+title) > u.Width {
		u.Heading(title)
		return
	}
	u.Line(u.Ink(brand, presentation.GroupColor) + " / " + u.Paint(title, presentation.Heading))
}

// Ink 与全屏界面共用主题色槽，保留用户主题对深浅背景的映射。
func (u UI) Ink(text, color string) string {
	if !u.ANSI || text == "" {
		return text
	}
	var code string
	switch color {
	case presentation.GroupColor:
		code = "\x1b[95m"
	case presentation.RuleColor:
		code = "\x1b[94m"
	case presentation.Accent:
		code = sgrCyan
	case presentation.DefaultColor:
		code = sgrGreen
	default:
		return text
	}
	return code + text + sgrReset
}

func (u UI) ReportRule(width int) string {
	if u.Dumb {
		return strings.Repeat("-", width)
	}
	if !u.ANSI {
		return strings.Repeat("─", width)
	}
	var b strings.Builder
	for i, color := range []string{presentation.GroupColor, presentation.RuleColor, presentation.Accent} {
		b.WriteString(u.Ink(strings.Repeat("─", (i+1)*width/3-i*width/3), color))
	}
	return b.String()
}
