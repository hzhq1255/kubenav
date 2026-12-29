package render

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

func Width(value string) int {
	return uniseg.StringWidth(value)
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
	total := Width(value)
	if total <= width {
		return value
	}
	if width < Width(ellipsis) {
		return strings.Repeat(".", width)
	}
	startWidth, endWidth := width-Width(ellipsis), 0
	if middle {
		endWidth = startWidth / 3
		startWidth -= endWidth
	}
	start, end, seen := 0, len(value), 0
	g := uniseg.NewGraphemes(value)
	for g.Next() {
		seen += g.Width()
		_, pos := g.Positions()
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
