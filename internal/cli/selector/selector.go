package selector

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

var ErrUnavailable = errs.New("terminal selection is unavailable")

const selectorHeaderStyle = "[::b]"

type selectorPanel uint8

const (
	selectorList selectorPanel = iota
	selectorHelp
	selectorDetails
)

type selectorPasteScreen struct {
	tcell.Screen
	initErr error
	pasting bool
}

func (s *selectorPasteScreen) Init() error {
	// SetScreen 会丢弃初始化错误，保留它以便选择器回退到编号菜单。
	s.initErr = s.Screen.Init()
	return s.initErr
}

func (s *selectorPasteScreen) PollEvent() tcell.Event {
	event := s.Screen.PollEvent()
	switch e := event.(type) {
	case *tcell.EventPaste:
		s.pasting = e.Start()
	case *tcell.EventKey:
		// tcell 把原始 LF 识别为 Ctrl-J；tview 聚合粘贴时只把 Enter 收为换行。
		if s.pasting && e.Key() == tcell.KeyCtrlJ {
			return tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)
		}
	}
	return event
}

// screen 为 nil 时，tcell 在 macOS 和 Linux 上使用控制终端 /dev/tty，
// 不接触用于返回会话路径的 stdout；测试可以传入模拟屏幕。
func choose(screen tcell.Screen, lang i18n.Language, defaultID func() string, rows []environment.Item, title string, switching bool) (environment.Item, error) {
	useDefaultScreen := screen == nil
	if useDefaultScreen {
		var err error
		screen, err = tcell.NewScreen()
		if err != nil {
			return environment.Item{}, ErrUnavailable
		}
	}
	pasteScreen := &selectorPasteScreen{Screen: screen}
	selector := tview.NewApplication().SetScreen(pasteScreen)
	if pasteScreen.initErr != nil {
		return environment.Item{}, ErrUnavailable
	}
	if useDefaultScreen {
		screen.DisableMouse()
	}
	selector.EnablePaste(true)
	search := tview.NewInputField().SetFieldStyle(tcell.StyleDefault)
	search.SetBackgroundColor(tcell.ColorDefault)
	view := &selectorView{
		Box: tview.NewBox(), search: search, lang: lang, title: lang.Text(title),
		rows: rows, defaultID: defaultID(), switching: switching,
	}
	search.SetChangedFunc(view.filter)
	view.filter("")

	var selected environment.Item
	confirmed, started := false, false
	selector.SetRoot(view, true).SetFocus(search).SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		view.screen = screen
		started = true
		return false
	}).SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC {
			selector.Stop()
			return nil
		}
		if !view.hasRoom() {
			return nil
		}
		if event.Key() == tcell.KeyRune && event.Rune() == '?' {
			view.togglePanel(selectorHelp)
			return nil
		}
		if event.Key() == tcell.KeyTab {
			if len(view.visible) > 0 {
				view.togglePanel(selectorDetails)
			}
			return nil
		}
		if view.panel != selectorList {
			view.scrollPanel(event.Key())
			return nil
		}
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
			if len(view.visible) > 0 && canConfirmFrame(view.screen, view.Box) {
				selected = rows[view.visible[view.current]]
				confirmed = true
				selector.Stop()
			}
		case tcell.KeyCtrlU:
			view.search.SetText("")
			view.searching = false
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
			if !view.searching && event.Rune() == '/' {
				view.searching = true
				return nil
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
			return environment.Item{}, ErrUnavailable
		}
		return environment.Item{}, errs.Wrap(err, "terminal selection failed")
	}
	if !confirmed {
		return environment.Item{}, interaction.ErrCancelled
	}
	return selected, nil
}

// 列表和只读详情共用同一焦点；只有列表可以确认条目。
type selectorView struct {
	*tview.Box
	search                        *tview.InputField
	screen                        tcell.Screen
	lang                          i18n.Language
	title                         string
	rows                          []environment.Item
	defaultID                     string
	visible                       []int
	current, first, pageSize      int
	searching                     bool
	switching                     bool
	panel                         selectorPanel
	offset, panelLimit, panelPage int
	layoutWidth                   int
	columns                       []selectorColumn
	cells                         [][]string
	nameSuffix                    []string
}

func (v *selectorView) HasFocus() bool { return v.search.HasFocus() }

func (v *selectorView) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return v.search.InputHandler()
}

func (v *selectorView) PasteHandler() func(string, func(tview.Primitive)) {
	return func(text string, focus func(tview.Primitive)) {
		if !v.hasRoom() || v.panel != selectorList {
			return
		}
		// 输入框只显示一行，不能让看不见的行参与筛选。
		text = strings.TrimRight(text, "\r\n")
		if text == "" || strings.ContainsAny(text, "\r\n") {
			return
		}
		v.search.PasteHandler()(text, focus)
	}
}

func (v *selectorView) filter(query string) {
	v.searching = query != ""
	words := words(query)
	// 目录在选择期间固定。连续输入公共前缀时只需重画命中，候选变化才重算列宽。
	previous := v.visible
	v.visible = previous[:0]
	for i, item := range v.rows {
		if matches(item, words) {
			if n := len(v.visible); n >= len(previous) || previous[n] != i {
				v.layoutWidth = 0
			}
			v.visible = append(v.visible, i)
		}
	}
	if len(previous) != len(v.visible) {
		v.layoutWidth = 0
	}
	v.current, v.first = 0, 0
}

func words(query string) []string { return strings.Fields(strings.ToLower(query)) }

// matches 逐词匹配原始字段，忽略大小写；不会搜索隐藏的 ID。
func matches(item environment.Item, words []string) bool {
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

// 缩放通知可能晚于回车，屏幕缓存和上一帧可能同时过期。
func canConfirmFrame(screen tcell.Screen, box *tview.Box) bool {
	_, _, width, height := box.GetRect()
	w, h := screen.Size()
	if !selectorRoom(width, height) || width != w || height != h {
		return false
	}
	if tty, ok := screen.Tty(); ok {
		size, err := tty.WindowSize()
		return err == nil && size.Width == width && size.Height == height
	}
	return true
}

func (v *selectorView) hasRoom() bool {
	_, _, width, height := v.GetRect()
	if v.screen != nil {
		// tview 可能延后重绘尺寸变更；不在窗口实际过小时接受输入。
		w, h := v.screen.Size()
		width, height = min(width, w), min(height, h)
	}
	return selectorRoom(width, height)
}

func (v *selectorView) togglePanel(panel selectorPanel) {
	if v.panel == panel {
		panel = selectorList
	}
	v.panel, v.offset = panel, 0
}

func (v *selectorView) scrollPanel(key tcell.Key) {
	switch key {
	case tcell.KeyUp:
		v.offset--
	case tcell.KeyDown:
		v.offset++
	case tcell.KeyPgUp:
		v.offset -= v.panelPage
	case tcell.KeyPgDn:
		v.offset += v.panelPage
	case tcell.KeyHome:
		v.offset = 0
	case tcell.KeyEnd:
		v.offset = v.panelLimit
	}
	v.offset = min(max(0, v.offset), v.panelLimit)
}

func (v *selectorView) enterLabel() string {
	if v.switching {
		return v.lang.Text("Enter Switch")
	}
	return v.lang.Text("Enter Select")
}

func (v *selectorView) Draw(screen tcell.Screen) {
	x, y, width, height := v.GetRect()
	if width <= 0 || height <= 0 {
		return
	}
	tr := v.lang.Text
	bottom := y + height
	line := func(text string) {
		if y < bottom {
			printSelectorLine(screen, text, x, y, width)
			y++
		}
	}
	if !selectorRoom(width, height) {
		screen.HideCursor()
		for _, part := range presentation.Wrap(tr("Enlarge to at least 36 × 12."), width) {
			// 能显示两行时，至少把取消键留在屏幕上。
			if height > 1 && y == bottom-1 {
				break
			}
			line(tview.Escape(part))
		}
		line(tview.Escape(tr("Esc Cancel")))
		return
	}
	frame := presentation.FrameWidth(width)
	x += (width - frame) / 2
	width = frame
	if v.panel != selectorList {
		v.drawPanel(screen, x, y, width, height)
		return
	}
	bottom = y + min(height, max(18, len(v.visible)+13))
	line(pickerTitle(v.title, width))
	full := height >= 15
	if full {
		line(presentation.Rule(width, func(color, part string) string { return tint(color) + part }))
	}
	infoY := y
	y++
	bottom--
	footer := tr("Esc Cancel") + "  " + tr("? Help")
	if len(v.visible) > 0 {
		footer = v.enterLabel() + "  " + footer
	}
	y += v.drawSearch(screen, x, y, width, full)
	if !v.searching {
		if withSearch := footer + "  " + tr("/ Search"); render.Width(withSearch) <= width {
			footer = withSearch
		}
	}
	if len(v.visible) > 0 && render.Width(footer+"  "+tr("↑↓ Move")) <= width {
		footer += "  " + tr("↑↓ Move")
	}
	printSelectorLine(screen, pickerKeys(footer), x, bottom, width)
	if full {
		bottom--
		printSelectorCell(screen, strings.Repeat("─", width), tint(presentation.Muted), x, bottom, width)
	}
	if len(v.visible) == 0 {
		printSelectorLine(screen, v.scopeLine("0 / 0", width), x, infoY, width)
		for _, part := range presentation.Wrap(tr("No matching contexts. Edit the search or press Ctrl-U to clear it."), width) {
			line(tview.Escape(part))
		}
		return
	}
	v.layout(width)
	summaryRows := 2
	if full {
		summaryRows = 3
	}
	v.pageSize = bottom - y - 1 - summaryRows // 单行表头；至少显示一个候选。
	v.first = max(v.current-v.pageSize+1, min(v.current, v.first))
	v.first = min(v.first, max(0, len(v.visible)-v.pageSize))
	end := min(len(v.visible), v.first+v.pageSize)
	info := fmt.Sprintf("%d–%d / %d", v.first+1, end, len(v.visible))
	printSelectorLine(screen, v.scopeLine(info, width), x, infoY, width)
	v.drawTable(screen, x, y, width, end)
	v.drawSummary(screen, x, bottom-summaryRows, width, summaryRows)
}

func (v *selectorView) drawTable(screen tcell.Screen, x, y, width, end int) {
	var query []string
	if v.searching {
		query = words(v.search.GetText())
	}
	columnX := x + selectorNameX
	for j, col := range v.columns {
		printSelectorCell(screen, v.lang.Text(col.label), selectorHeaderStyle, columnX, y, col.width)
		columnX += col.width + columnGap(j)
	}
	y++
	for i := v.first; i < end; i++ {
		if i == v.current {
			focusBand(screen, x, y, width)
		}
		nameStyle, detailStyle := v.drawGutter(screen, x, y, width, i, end)
		item := v.rows[v.visible[i]]
		markStyle := tint(presentation.DefaultColor) + "[::b]"
		if i == v.current {
			markStyle = detailStyle
		}
		printSelectorCell(screen, interaction.CurrentMark(item.ID, v.defaultID), markStyle, x+selectorMarkerX, y, 1)
		columnX = x + selectorNameX
		for j, col := range v.columns {
			style := detailStyle
			switch col.label {
			case "Name":
				style = nameStyle
			case "Namespace":
				style += tint(presentation.Accent)
			case "Group":
				style += tint(presentation.GroupColor)
			case "API Server":
				style += tint(presentation.Muted)
			case "Status":
				style = selectorStyle(presentation.Failure)
			}
			if i == v.current && j > 0 {
				style = detailStyle
			}
			raw := ""
			if len(query) > 0 && col.label != "Status" {
				raw = col.value(item)
				if col.label == "Namespace" {
					raw = item.Namespace
				}
			}
			mode := presentation.Substring
			if col.label == "API Server" {
				mode = presentation.ServerOrigin
			}
			value := v.cells[i][j]
			if j == 0 && v.nameSuffix[i] != "" {
				suffix := v.nameSuffix[i]
				value = strings.TrimSuffix(value, suffix)
				printSelectorCell(screen, suffix, style, columnX+render.Width(value), y, render.Width(suffix))
			}
			pickerValue(screen, value, raw, style, query, mode, columnX, y, col.width)
			columnX += col.width + columnGap(j)
		}
		y++
	}
}

func (v *selectorView) drawGutter(screen tcell.Screen, x, y, width, row, end int) (nameStyle, detailStyle string) {
	if row == v.first && v.first > 0 {
		printSelectorCell(screen, "↑", "[::d]", x, y, 1)
	} else if row == end-1 && end < len(v.visible) {
		printSelectorCell(screen, "↓", "[::d]", x, y, 1)
	}
	if row == v.current {
		return selectorStyle(presentation.Focus) + "[::u]", tint(presentation.RowText) + selectorStyle(presentation.Heading)
	}
	return "[::b]", ""
}

func selectorValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return presentation.Display(value)
}

func selectorStyle(role presentation.Role) string {
	switch role {
	case presentation.Focus:
		if !presentation.PlainColors() {
			return "[" + presentation.RowText + "::b]"
		}
		return "[::b]"
	case presentation.Warning:
		if !presentation.PlainColors() {
			return "[yellow]"
		}
	case presentation.Failure:
		if !presentation.PlainColors() {
			return "[red]"
		}
	case presentation.Heading:
		return "[::b]"
	}
	return ""
}

// 省略号也使用本列样式，不拆开宽字符或组合字符。
func printSelectorCell(screen tcell.Screen, text, style string, x, y, width int) {
	if width <= 0 {
		return
	}
	text = render.Clip(text, width, false, "…")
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
