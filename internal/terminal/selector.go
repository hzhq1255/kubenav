package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/rivo/tview"
)

var errSelectorUnavailable = errors.New("terminal selection is unavailable")

const (
	selectorListLimit       = 10
	selectorMediumThreshold = uiWide
	selectorBottomPadding   = 1
	selectorHeaderStyle     = "[::b]"
)

// screen 为 nil 时，tcell 在 macOS 和 Linux 上使用控制终端 /dev/tty，
// 不接触用于返回会话路径的 stdout；测试可以传入模拟屏幕。
func (a app) chooseOnScreen(screen tcell.Screen, rows []directory.Item, title string) (directory.Item, error) {
	selector := tview.NewApplication().EnablePaste(true)
	if screen != nil {
		selector.SetScreen(screen)
	}
	search := tview.NewInputField().SetFieldStyle(tcell.StyleDefault)
	search.SetBackgroundColor(tcell.ColorDefault)
	view := &selectorView{
		Box: tview.NewBox(), search: search, lang: a.lang, title: a.lang.text(title),
		rows: rows, defaultID: a.environment.DefaultID(),
	}
	search.SetChangedFunc(view.filter)
	view.filter("")

	var selected directory.Item
	confirmed, started := false, false
	selector.SetRoot(view, true).SetFocus(search).SetBeforeDrawFunc(func(tcell.Screen) bool {
		started = true
		return false
	}).SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyUp:
			view.move(-1)
		case tcell.KeyDown:
			view.move(1)
		case tcell.KeyPgUp:
			view.move(-view.pageSize)
		case tcell.KeyPgDn:
			view.move(view.pageSize)
		case tcell.KeyEnter:
			if len(view.visible) > 0 && view.canConfirm() {
				selected = rows[view.visible[view.current]]
				confirmed = true
				selector.Stop()
			}
		case tcell.KeyEscape, tcell.KeyCtrlC:
			selector.Stop()
		case tcell.KeyHome, tcell.KeyEnd:
			if view.searching {
				return event
			}
			if event.Key() == tcell.KeyHome {
				view.move(-len(view.visible))
			} else {
				view.move(len(view.visible))
			}
		case tcell.KeyRune:
			if !view.searching && event.Modifiers() == tcell.ModNone {
				switch event.Rune() {
				case '?':
					view.help = !view.help
					return nil
				case '/':
					view.searching, view.help = true, false
					return nil
				}
			}
			return event
		default:
			return event
		}
		return nil
	})
	if err := selector.Run(); err != nil {
		if !started {
			// 例如 stdin 是 PTY 但进程没有控制终端；尚未开始接收按键，可以用编号菜单。
			return directory.Item{}, errSelectorUnavailable
		}
		return directory.Item{}, fmt.Errorf("terminal selection failed: %w", err)
	}
	if !confirmed {
		return directory.Item{}, errCancelled
	}
	return selected, nil
}

// 提示和标题始终在上方；窄屏在列表下方显示当前项详情。
type selectorView struct {
	*tview.Box
	search                   *tview.InputField
	lang                     language
	title                    string
	rows                     []directory.Item
	defaultID                string
	duplicates               map[string]int
	visible                  []int
	current, first, pageSize int
	searching, help          bool
}

func (v *selectorView) HasFocus() bool { return v.search.HasFocus() }

func (v *selectorView) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return v.search.InputHandler()
}

func (v *selectorView) PasteHandler() func(string, func(tview.Primitive)) {
	return v.search.PasteHandler()
}

func (v *selectorView) filter(query string) {
	if query != "" {
		v.searching, v.help = true, false
	}
	words := strings.Fields(strings.ToLower(query))
	v.visible = v.visible[:0]
	for i, item := range v.rows {
		if selectorMatches(item, words) {
			v.visible = append(v.visible, i)
		}
	}
	v.current, v.first = 0, 0
}

// selectorMatches 逐词匹配表格中可见的各列，忽略大小写；ID 只用于返回原条目。
func selectorMatches(item directory.Item, words []string) bool {
	fields := []string{
		item.Name, item.Group, strings.Join(item.Tags, " "),
		item.Server, item.Context, item.User, item.Namespace,
	}
	for _, word := range words {
		matched := false
		for _, field := range fields {
			if strings.Contains(strings.ToLower(field), word) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (v *selectorView) move(delta int) {
	v.current = min(max(0, v.current+delta), max(0, len(v.visible)-1))
}

func selectorRoom(width, height int) bool { return width >= 36 && height >= 12 }

func (v *selectorView) canConfirm() bool {
	_, _, width, height := v.GetRect()
	return selectorRoom(width, height)
}

func (v *selectorView) Draw(screen tcell.Screen) {
	x, y, width, height := v.GetRect()
	if width <= 0 || height <= 0 {
		return
	}
	tr := v.lang.text
	bottom := y + height
	line := func(text string) {
		if y < bottom {
			printSelectorLine(screen, text, x, y, width)
			y++
		}
	}
	if !selectorRoom(width, height) {
		screen.HideCursor()
		line(tview.Escape(tr("Enlarge the terminal to select.")))
		line(tview.Escape(tr("Esc Cancel")))
		return
	}
	line(selectorStyle(uiHeading) + tview.Escape(v.title))
	hasDefault := false
	for _, i := range v.visible {
		hasDefault = hasDefault || currentMark(v.rows[i].ID, v.defaultID) != ""
	}
	if hasDefault {
		line(tview.Escape(tr("* = global default")))
	}
	footer := tr("↑↓  Type to filter  Enter Select  Esc Cancel")
	if cellWidth(footer) > width {
		footer = tr("↑↓  Enter Select  Esc Cancel  ? Help")
	}
	if v.help {
		bottom--
		printSelectorLine(screen, tview.Escape(tr("/ Search  PgUp/PgDn Page  Home/End First/Last  Ctrl-C Cancel")), x, bottom, width)
	}
	bottom--
	if len(v.visible) == 0 {
		footer = tr("Type to filter  Esc Cancel")
	}
	printSelectorLine(screen, tview.Escape(footer), x, bottom, width)
	if v.searching {
		_, labelWidth := tview.Print(screen, tr("Search: "), x, y, width, tview.AlignLeft, tcell.ColorDefault)
		v.search.SetRect(x+labelWidth, y, width-labelWidth, 1)
		v.search.Draw(screen)
		y++
	} else {
		screen.HideCursor()
	}
	if len(v.visible) == 0 {
		line(tview.Escape(tr("No matching contexts")))
		return
	}
	bodyHeight := bottom - y
	v.pageSize = 1
	if bodyHeight == 0 {
		return
	}
	header := bodyHeight >= 2
	if header {
		bodyHeight--
	}
	table := width >= selectorMediumThreshold
	if table {
		bodyHeight = max(1, bodyHeight-selectorBottomPadding)
		v.pageSize = bodyHeight
	} else {
		// 窄窗口在列表下方给详情留空间，并保留原来的分页上限。
		v.pageSize = min(selectorListLimit, max(1, bodyHeight-min(6, bodyHeight/2)))
	}
	v.first = max(v.current-v.pageSize+1, min(v.current, v.first))
	v.first = min(v.first, max(0, len(v.visible)-v.pageSize))
	end := min(len(v.visible), v.first+v.pageSize)
	if table {
		v.drawTable(screen, x, y, width, end, header)
	} else {
		nameWidth := v.drawCompactList(screen, x, y, width, end, header)
		if len(v.visible) != 0 {
			listHeight := end - v.first
			v.drawDetails(screen, x, bottom-bodyHeight+listHeight, width, bodyHeight-listHeight, nameWidth)
		}
	}
}

type selectorColumn struct {
	label        string
	width, share int
	value        func(directory.Item) string
}

func selectorColumns(width int, lang language, rows []directory.Item) []selectorColumn {
	columns := []selectorColumn{
		{"Name", 20, 3, func(item directory.Item) string { return item.Name }},
		{"API Server", 32, 5, func(item directory.Item) string { return item.Server }},
		{"Context", 17, 3, func(item directory.Item) string { return item.Context }},
	}
	remaining := width - selectorNameX
	for _, col := range columns {
		remaining -= max(col.width, cellWidth(lang.text(col.label))) + selectorColumnGap
	}
	for _, column := range []selectorColumn{
		{"User ref", 14, 2, func(item directory.Item) string { return item.User }},
		{"Group", 11, 1, func(item directory.Item) string { return item.Group }},
		{"Tags", 12, 1, func(item directory.Item) string { return strings.Join(item.Tags, ", ") }},
		{"Namespace", 13, 2, func(item directory.Item) string { return selectorNamespace(item, lang) }},
	} {
		cost := max(column.width, cellWidth(lang.text(column.label))) + selectorColumnGap
		if cost > remaining {
			continue
		}
		for _, item := range rows {
			if strings.TrimSpace(column.value(item)) != "" {
				columns = append(columns, column)
				remaining -= cost
				break
			}
		}
	}
	remaining, shares := width-selectorNameX-selectorColumnGap*(len(columns)-1), 0
	for i := range columns {
		col := &columns[i]
		col.label = lang.text(col.label)
		col.width = max(col.width, cellWidth(col.label))
		remaining -= col.width
		shares += col.share
	}
	// 按权重分配余量，优先给地址、名称和上下文；累积计算不丢弃零散字格。
	allocated, cumulative := 0, 0
	for i := range columns {
		cumulative += columns[i].share
		next := remaining * cumulative / shares
		columns[i].width += next - allocated
		allocated = next
	}
	return columns
}

const (
	selectorMarkerX   = 4
	selectorColumnGap = 2
	selectorNameX     = selectorMarkerX + 1 + selectorColumnGap
)

func (v *selectorView) drawTable(screen tcell.Screen, x, y, width, end int, header bool) {
	rows := make([]directory.Item, 0, len(v.visible))
	for _, index := range v.visible {
		rows = append(rows, v.rows[index])
	}
	columns := selectorColumns(width, v.lang, rows)
	start := x + selectorNameX
	if header {
		columnX := start
		for _, col := range columns {
			printSelectorCell(screen, col.label, selectorHeaderStyle, columnX, y, col.width)
			columnX += col.width + selectorColumnGap
		}
		y++
	}
	for i := v.first; i < end; i++ {
		nameStyle, detailStyle := v.drawGutter(screen, x, y, width, i, end)
		item := v.rows[v.visible[i]]
		printSelectorCell(screen, currentMark(item.ID, v.defaultID), detailStyle, x+selectorMarkerX, y, 1)
		columnX := start
		for j, col := range columns {
			style := detailStyle
			value := selectorValue(col.value(item))
			if j == 0 {
				style = nameStyle
				value = v.optionName(v.visible[i], col.width)
			} else if col.label == v.lang.text("API Server") {
				value = clipCells(value, col.width, true, "…")
			}
			printSelectorCell(screen, value, style, columnX, y, col.width)
			columnX += col.width + selectorColumnGap
		}
		y++
	}
}

func (v *selectorView) drawCompactList(screen tcell.Screen, x, y, width, end int, header bool) int {
	nameLabel := v.lang.text("Name")
	showContext := width >= uiNarrow
	available := width - selectorNameX
	nameWidth := cellWidth(nameLabel)
	for _, row := range v.visible {
		nameWidth = max(nameWidth, cellWidth(display(v.rows[row].Name)))
	}
	if showContext {
		nameWidth = min(max(nameWidth, 14), available/2)
	} else {
		nameWidth = available
	}
	contextStart := selectorNameX + nameWidth + selectorColumnGap
	if header {
		printSelectorCell(screen, nameLabel, selectorHeaderStyle, x+selectorNameX, y, nameWidth)
		if showContext {
			printSelectorCell(screen, v.lang.text("Context"), selectorHeaderStyle, x+contextStart, y, width-contextStart)
		}
		y++
	}

	for i := v.first; i < end; i++ {
		nameStyle, detailStyle := v.drawGutter(screen, x, y, width, i, end)
		item := v.rows[v.visible[i]]
		printSelectorCell(screen, currentMark(item.ID, v.defaultID), detailStyle, x+selectorMarkerX, y, 1)
		printSelectorCell(screen, v.optionName(v.visible[i], nameWidth), nameStyle, x+selectorNameX, y, nameWidth)
		if showContext {
			printSelectorCell(screen, selectorValue(item.Context), detailStyle, x+contextStart, y, width-contextStart)
		}
		y++
	}
	return nameWidth
}

func (v *selectorView) optionName(index, width int) string {
	name := selectorValue(v.rows[index].Name)
	if v.duplicates == nil {
		v.duplicates = make(map[string]int, len(v.rows))
		for _, item := range v.rows {
			v.duplicates[selectorValue(item.Name)]++
		}
	}
	if v.duplicates[name] > 1 {
		suffix := fmt.Sprintf(" #%d", index+1)
		return clipCells(name, width-cellWidth(suffix), false, "…") + suffix
	}
	return clipCells(name, width, false, "…")
}

func (v *selectorView) drawGutter(screen tcell.Screen, x, y, width, row, end int) (nameStyle, detailStyle string) {
	if row == v.first && v.first > 0 {
		printSelectorCell(screen, "↑", "[::d]", x, y, 1)
	} else if row == end-1 && end < len(v.visible) {
		printSelectorCell(screen, "↓", "[::d]", x, y, 1)
	}
	if row == v.current {
		if width > 2 {
			printSelectorCell(screen, ">", selectorStyle(uiFocus), x+2, y, 1)
		}
		return selectorStyle(uiFocus), selectorStyle(uiHeading)
	}
	return "", ""
}

func selectorValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return display(value)
}

func (v *selectorView) drawDetails(screen tcell.Screen, x, y, width, height, nameWidth int) {
	if height == 0 {
		return
	}
	tr := v.lang.text
	item := v.rows[v.visible[v.current]]
	printSelectorLine(screen, selectorStyle(uiHeading)+tview.Escape(tr("Selected context")), x+2, y, width-2)
	fields := [][2]string{
		{tr("API Server"), item.Server}, {tr("Context"), item.Context},
		{tr("User"), item.User}, {tr("Namespace"), selectorNamespace(item, v.lang)},
		{tr("Group"), item.Group}, {tr("Tags"), strings.Join(item.Tags, ", ")},
	}
	if cellWidth(display(item.Name)) > nameWidth {
		fields = append([][2]string{{tr("Name"), item.Name}}, fields...)
	}
	column := 0
	for _, field := range fields {
		if strings.TrimSpace(field[1]) != "" {
			column = max(column, cellWidth(field[0])+5)
		}
	}
	used := 1
	for _, field := range fields {
		if used == height {
			break
		}
		if strings.TrimSpace(field[1]) != "" {
			tview.Print(screen, tview.Escape(field[0]+":"), x+2, y+used, width-2, tview.AlignLeft, tcell.ColorDefault)
			printSelectorCell(screen, clipCells(display(field[1]), width-column, field[0] == tr("API Server"), "…"), "", x+column, y+used, width-column)
			used++
		}
	}
}

func selectorStyle(role uiRole) string {
	switch role {
	case uiFocus:
		if !plainColors() {
			return "[aqua::b]"
		}
		return "[::b]"
	case uiWarning:
		if !plainColors() {
			return "[yellow]"
		}
	case uiHeading:
		return "[::b]"
	}
	return ""
}

// 省略号也使用本列样式，不拆开宽字符或组合字符。
func printSelectorCell(screen tcell.Screen, text, style string, x, y, width int) {
	if width <= 0 {
		return
	}
	text = clipCells(text, width, false, "…")
	tview.Print(screen, style+tview.Escape(text), x, y, width, tview.AlignLeft, tcell.ColorDefault)
}

func printSelectorLine(screen tcell.Screen, text string, x, y, width int) {
	if tview.TaggedStringWidth(text) > width {
		_, used := tview.Print(screen, text, x, y, width-1, tview.AlignLeft, tcell.ColorDefault)
		tview.Print(screen, "…", x+used, y, 1, tview.AlignLeft, tcell.ColorDefault)
		return
	}
	tview.Print(screen, text, x, y, width, tview.AlignLeft, tcell.ColorDefault)
}
