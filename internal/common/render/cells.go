package render

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

// 只在整串由可打印 ASCII 和基本汉字组成时逐字计宽。
// 遇到组合标记、变体选择符等，交还完整字符串，避免在字素中间分段。
func measure(value string) (width int, ascii bool) {
	for _, r := range value {
		switch {
		case r >= ' ' && r <= '~':
			width++
		case r >= '\u4e00' && r <= '\u9fff':
			width += 2
		default:
			return uniseg.StringWidth(value), false
		}
	}
	return width, width == len(value)
}

func Width(value string) int {
	width, _ := measure(value)
	return width
}

// 优先在空白处折行，不在组合字符或宽字符中间切断。
func Split(text string, width int) (string, string) {
	return SplitLine(text, width, true)
}

func SplitLine(text string, width int, wordWrap bool) (string, string) {
	if Width(text) <= width {
		return text, ""
	}
	g := uniseg.NewGraphemes(text)
	var end, used, lastSpace int
	for g.Next() {
		if end > 0 && used+g.Width() > width {
			break
		}
		begin, next := g.Positions()
		if wordWrap && begin > 0 && strings.TrimSpace(g.Str()) == "" {
			lastSpace = begin
		}
		end, used = next, used+g.Width()
	}
	if !wordWrap {
		return text[:end], text[end:]
	}
	if lastSpace > 0 {
		end = lastSpace
	}
	return strings.TrimRightFunc(text[:end], unicode.IsSpace), strings.TrimLeftFunc(text[end:], unicode.IsSpace)
}

func Clip(value string, width int, middle bool, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	total, ascii := measure(value)
	if total <= width {
		return value
	}
	dots := Width(ellipsis)
	if width < dots {
		return strings.Repeat(".", width)
	}
	startWidth, endWidth := width-dots, 0
	if middle {
		endWidth = startWidth / 3
		startWidth -= endWidth
	}
	if ascii {
		return value[:startWidth] + ellipsis + value[len(value)-endWidth:]
	}
	start, end, seen := 0, len(value), 0
	for rest, state := value, -1; rest != ""; {
		var cells int
		_, rest, cells, state = uniseg.FirstGraphemeClusterInString(rest, state)
		seen += cells
		pos := len(value) - len(rest)
		if seen <= startWidth {
			start = pos
			continue
		}
		if !middle || total-seen <= endWidth {
			if middle {
				end = pos
			}
			break
		}
	}
	return value[:start] + ellipsis + value[end:]
}
