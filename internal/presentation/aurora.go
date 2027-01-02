package presentation

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/rivo/uniseg"
)

const Brand = "◆ KubeNav"

// TitlePrefix 紧凑窗口先保留任务名。各终端仅负责对前缀着色。
func TitlePrefix(title string, width int) string {
	const prefix = Brand + " / "
	if render.Width(prefix+title) > width {
		return ""
	}
	return prefix
}

func LabelRule(label string, width int, tone func(string, string) string) string {
	rest := width - render.Width(label) - 2
	if rest < 7 {
		return ""
	}
	return "  " + Rule(rest, tone)
}

const (
	RowBackground = "#005f87"
	RowText       = "#d7ffff"
	Accent        = "aqua"
	GroupColor    = "fuchsia"
	MatchColor    = "#ffff87"
	RuleColor     = "#5f87af"
	DefaultColor  = "lime"
	Muted         = "default"
)

// 普通窗口尽量保留原有列预算；大窗口两侧各留约 5%，不固定正文宽度。
func FrameWidth(width int) int {
	if width <= 118 {
		return width
	}
	return max(118, width-2*max(1, width/20))
}

// 把短列释放的空间匀给列间距，避免极宽终端中相邻字段相距过远。
func ColumnSpace(remaining, columns int) int {
	return min(12, max(0, remaining)/max(1, columns-1))
}

// 每段使用固定色，避免按终端宽度生成大量不同颜色。
var spectrum = [...]string{"#875faf", "#875fd7", "#5f5fd7", "#5f87d7", "#0087af", "#008787", "#00875f"}

func SearchEdges(width int) (string, string) {
	line := strings.Repeat("─", width-2)
	return "╭" + line + "╮", "╰" + line + "╯"
}

func StatusColor(role Role) string {
	switch role {
	case Success:
		return DefaultColor
	case Failure:
		return "red"
	case Warning:
		return "yellow"
	default:
		return Muted
	}
}

func Rule(width int, segment func(color, line string) string) string {
	var b strings.Builder
	for i, color := range spectrum {
		n := (i+1)*width/len(spectrum) - i*width/len(spectrum)
		if n > 0 {
			b.WriteString(segment(color, strings.Repeat("─", n)))
		}
	}
	return b.String()
}

// ListPadding 将短列表的富余高度按上少下多分配。筛选时按原目录固定起点。
func ListPadding(height, initial, content int) (top, bottom int) {
	spare := max(0, height-content)
	top = min(spare, max(0, height-initial)/3)
	return top, spare - top
}

// Highlight 只修饰已经筛选出的原值。按原文定位后映射到可见前后缀，
// 避免给补出的消歧编号、省略号和占位符着色。组合字符整簇绘制。
func Highlight(shown, original string, hits []bool, middle bool, paint func(string, bool) string) string {
	if len(hits) == 0 {
		return paint(shown, false)
	}
	raw := []rune(Display(original))
	visible := []rune(shown)
	mask := make([]bool, len(visible))
	prefix := len(visible)
	if !middle && len(visible) < len(raw) && strings.HasSuffix(shown, "…") {
		prefix--
	}
	i := 0
	for i < len(raw) && i < prefix && raw[i] == visible[i] {
		mask[i] = hits[i]
		i++
	}
	// 列表传入的名称已去掉消歧编号，原名中的空格和 # 仍参与匹配。
	if i < len(visible) && visible[i] == '…' {
		for j, k := len(visible)-1, len(raw)-1; j > i && k >= i && visible[j] == raw[k]; j, k = j-1, k-1 {
			mask[j] = hits[k]
		}
	}
	var b strings.Builder
	start, pos := 0, 0
	active := false
	g := uniseg.NewGraphemes(shown)
	for g.Next() {
		end := pos + len(g.Runes())
		hit := false
		for _, on := range mask[pos:end] {
			hit = hit || on
		}
		if hit != active {
			if pos > start {
				b.WriteString(paint(string(visible[start:pos]), active))
			}
			start, active = pos, hit
		}
		pos = end
	}
	b.WriteString(paint(string(visible[start:]), active))
	return b.String()
}
