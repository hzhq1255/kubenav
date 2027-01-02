package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

// Table 的选中样式会覆盖整行前景色。沿用它的滚动和导航，只把当前
// 可见的选中行重绘，保留命中高亮和默认标记。
type catalogTable struct {
	*tview.Table
	theme *tuiTheme
}

func (t *catalogTable) Draw(s tcell.Screen) {
	t.Table.Draw(s)
	row, _ := t.GetSelection()
	offset, _ := t.GetOffset()
	x, y, w, h := t.GetInnerRect()
	if row <= offset || row >= t.GetRowCount() || row-offset >= h || w <= 0 {
		return
	}
	cell := t.GetCell(row, 0)
	if cell.NotSelectable {
		return
	}
	y += row - offset
	bg, fg := tcell.ColorDefault, tcell.ColorDefault
	if t.HasFocus() && !t.theme.plain {
		bg = tcell.GetColor(presentation.RowBackground)
		fg = tcell.GetColor(presentation.RowText)
	}
	for i := range w {
		s.SetContent(x+i, y, ' ', nil, tcell.StyleDefault.Background(bg))
	}
	tview.Print(s, cell.Text, x, y, w, tview.AlignLeft, fg)
	// 标签重置可能恢复用户的深色默认前景。选中行统一使用浅色字，
	// 保留匹配字形及组合字符；直接映射到 256 色的浅青避开主题白色。
	if bg != tcell.ColorDefault {
		for col := x; col < x+w; {
			r, comb, style, size := s.GetContent(col, y)
			color, _, _ := style.Decompose()
			if color != tcell.GetColor(presentation.MatchColor) {
				style = style.Foreground(fg)
			}
			s.SetContent(col, y, r, comb, style.Background(bg))
			col += max(1, size)
		}
	}
}

func (theme tuiTheme) tone(color, text string) string {
	if theme.plain || color == "" {
		return text
	}
	return "[" + color + "]" + text + "[-]"
}

func (theme tuiTheme) directoryCursor(on bool) string {
	if on {
		return theme.tone(presentation.Accent, "[::b]▌> [::-]")
	}
	return "   "
}

func (theme tuiTheme) footerKeys(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		words := strings.Split(line, " ")
		for j, word := range words {
			switch word {
			case "Enter", "Esc", "↑↓", "Tab", "Space", "PgUp/PgDn", "PgUp", "PgDn", "F1", "a", "Ctrl-C", "Ctrl-U":
				words[j] = theme.key(word)
			default:
				words[j] = tview.Escape(word)
			}
		}
		lines[i] = strings.Join(words, " ")
	}
	return strings.Join(lines, "\n")
}

func (theme tuiTheme) key(text string) string {
	return theme.tone(presentation.RowText+":"+presentation.RowBackground, "[::b]"+tview.Escape(text)+"[-:-:-]")
}

func (theme tuiTheme) shortcut(text string) string {
	parts := strings.Split(text, "  ")
	for i, part := range parts {
		key, label, ok := strings.Cut(part, " ")
		if ok {
			parts[i] = theme.key(key) + " " + tview.Escape(label)
		}
	}
	return strings.Join(parts, "  ")
}

func (theme tuiTheme) labelRule(label string, width int) string {
	return presentation.LabelRule(label, width, theme.tone)
}

func (u *terminalUI) renderHeader(product, defaultLine string) {
	tone := u.theme.tone
	title := tone(presentation.GroupColor, "[::b]◆ KubeNav[::-]") + u.theme.paint(product+"  ·  ", presentation.Plain) + tone(presentation.Accent, u.switchScope)
	current := tone(presentation.DefaultColor, tview.Escape(defaultLine))
	if u.headerRows <= 2 {
		u.header.SetText(title + "\n" + current + u.theme.labelRule(defaultLine, u.frameWidth))
		return
	}
	top, bottom := presentation.SearchEdges(u.frameWidth)
	query, color := u.query, presentation.Accent
	if query == "" {
		query, color = u.backend.Lang.Text("Search names, groups and tags"), presentation.Muted
	}
	query = render.Clip(presentation.Display(query), u.frameWidth-6, false, "…")
	field := tone(presentation.Accent, "[::b]│ / [::-]") + tone(color, tview.Escape(query)) + strings.Repeat(" ", u.frameWidth-5-render.Width(query)) + tone(presentation.RuleColor, "│")
	u.header.SetText(strings.Join([]string{title, presentation.Rule(u.frameWidth, tone), current, tone(presentation.RuleColor, top), field, tone(presentation.RuleColor, bottom)}, "\n"))
}

func (theme tuiTheme) match(value, raw, base string, words []string) string {
	return presentation.Highlight(value, raw, environment.CatalogSearch.Hits(raw, words), false, func(part string, hit bool) string {
		text := tview.Escape(part)
		if hit {
			return theme.tone(presentation.MatchColor+":"+presentation.RowBackground, "[::bu]"+text+"[::U][-:-:-]")
		}
		if base == "" {
			return "[::b]" + text + "[::-]"
		}
		return theme.tone(base, text)
	})
}

func (theme tuiTheme) tags(value string, tags, words []string) string {
	var b strings.Builder
	for i, tag := range tags {
		if i > 0 {
			if !strings.HasPrefix(value, ", ") {
				break
			}
			b.WriteString(", ")
			value = value[2:]
		}
		part := presentation.Display(tag)
		if !strings.HasPrefix(value, part) {
			b.WriteString(theme.match(value, tag, presentation.Muted, words))
			return b.String()
		}
		b.WriteString(theme.match(part, tag, presentation.Muted, words))
		value = value[len(part):]
	}
	return b.String() + tview.Escape(value)
}
