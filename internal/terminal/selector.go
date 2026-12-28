package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/rivo/tview"
)

var errSelectorUnavailable = errors.New("terminal selection is unavailable")

const (
	selectorBottomPadding = 1 // 命名空间选择器仍使用原有布局。
	selectorHeaderStyle   = "[::b]"
)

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
func (a app) chooseOnScreen(screen tcell.Screen, rows []environment.Item, title string) (environment.Item, error) {
	useDefaultScreen := screen == nil
	if useDefaultScreen {
		var err error
		screen, err = tcell.NewScreen()
		if err != nil {
			return environment.Item{}, errSelectorUnavailable
		}
	}
	pasteScreen := &selectorPasteScreen{Screen: screen}
	selector := tview.NewApplication().SetScreen(pasteScreen)
	if pasteScreen.initErr != nil {
		return environment.Item{}, errSelectorUnavailable
	}
	if useDefaultScreen {
		screen.DisableMouse()
	}
	selector.EnablePaste(true)
	search := tview.NewInputField().SetFieldStyle(tcell.StyleDefault)
	search.SetBackgroundColor(tcell.ColorDefault)
	view := &selectorView{
		Box: tview.NewBox(), search: search, lang: a.lang, title: a.lang.Text(title),
		rows: rows, defaultID: a.environment.DefaultID(),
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
			if len(view.visible) > 0 {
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
			return environment.Item{}, errSelectorUnavailable
		}
		return environment.Item{}, fmt.Errorf("terminal selection failed: %w", err)
	}
	if !confirmed {
		return environment.Item{}, errCancelled
	}
	return selected, nil
}

// 列表和只读详情共用同一焦点；只有列表可以确认条目。
type selectorView struct {
	*tview.Box
	search                        *tview.InputField
	screen                        tcell.Screen
	lang                          locale.Language
	title                         string
	rows                          []environment.Item
	defaultID                     string
	visible                       []int
	current, first, pageSize      int
	searching                     bool
	panel                         selectorPanel
	offset, panelLimit, panelPage int
	layoutWidth                   int
	columns                       []selectorColumn
	cells                         [][]string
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
	v.layoutWidth = 0
	words := selectorWords(query)
	v.visible = v.visible[:0]
	for i, item := range v.rows {
		if selectorMatches(item, words) {
			v.visible = append(v.visible, i)
		}
	}
	v.current, v.first = 0, 0
}

func selectorWords(query string) []string { return strings.Fields(strings.ToLower(query)) }

// selectorMatches 逐词匹配原始字段，忽略大小写；不会搜索隐藏的 ID。
func selectorMatches(item environment.Item, words []string) bool {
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
		for _, part := range tuiWrap(tr("Enlarge to at least 36 × 12."), width) {
			// 能显示两行时，至少把取消键留在屏幕上。
			if height > 1 && y == bottom-1 {
				break
			}
			line(tview.Escape(part))
		}
		line(tview.Escape(tr("Esc Cancel")))
		return
	}
	if v.panel != selectorList {
		v.drawPanel(screen, x, y, width, height)
		return
	}
	line(selectorStyle(uiHeading) + tview.Escape(v.title))
	infoY := y
	y++
	bottom--
	footer := tr("Esc Cancel") + "  " + tr("? Help")
	if len(v.visible) > 0 {
		footer = tr("Enter Select") + "  " + footer
	}
	if v.searching {
		hint := tr("Ctrl-U Clear")
		fieldEnd := width - render.Width(hint) - 2
		_, labelWidth := tview.Print(screen, tr("Search: "), x, y, width, tview.AlignLeft, tcell.ColorDefault)
		v.search.SetRect(x+labelWidth, y, fieldEnd-labelWidth, 1)
		v.search.Draw(screen)
		printSelectorCell(screen, hint, "", x+fieldEnd+2, y, width-fieldEnd-2)
		y++
	} else {
		screen.HideCursor()
		if withSearch := footer + "  " + tr("/ Search"); render.Width(withSearch) <= width {
			footer = withSearch
		}
	}
	printSelectorLine(screen, tview.Escape(footer), x, bottom, width)
	if len(v.visible) == 0 {
		for _, part := range tuiWrap(tr("No matching contexts. Edit the search or press Ctrl-U to clear it."), width) {
			line(tview.Escape(part))
		}
		return
	}
	v.layout(width)
	summaryRows := 3
	if height < 15 {
		summaryRows = 2
	}
	v.pageSize = bottom - y - 1 - summaryRows // 单行表头；至少显示一个候选。
	v.first = max(v.current-v.pageSize+1, min(v.current, v.first))
	v.first = min(v.first, max(0, len(v.visible)-v.pageSize))
	end := min(len(v.visible), v.first+v.pageSize)
	info := fmt.Sprintf("%d–%d / %d", v.first+1, end, len(v.visible))
	for _, index := range v.visible {
		if currentMark(v.rows[index].ID, v.defaultID) != "" {
			legend := tr("* = global default")
			if render.Width(info+"  "+legend) <= width {
				info += "  " + legend
			} else {
				info = legend
			}
			break
		}
	}
	printSelectorLine(screen, tview.Escape(info), x, infoY, width)
	v.drawTable(screen, x, y, width, end)
	v.drawSummary(screen, x, y+1+end-v.first, width, summaryRows)
}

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
	case width < uiNarrow:
		columns[0].width = budget
	case width < uiWide:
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
			{"Namespace", max(13, render.Width(tr("default (implicit)"))), 2, func(item environment.Item) string { return selectorNamespace(item, v.lang) }},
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
		shares := 0
		for _, col := range columns {
			shares += col.share
		}
		// 按权重分配余量，优先给地址、名称和上下文。
		allocated, cumulative := 0, 0
		for i := range columns {
			cumulative += columns[i].share
			next := remaining * cumulative / shares
			columns[i].width += next - allocated
			allocated = next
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
			cells[i] = render.Clip(value, col.width, col.label == "API Server", "…")
		}
		if names[selectorValue(item.Name)] > 1 {
			cells[0] = selectorNumberedName(item.Name, columns[0].width, index)
		}
		v.cells[row] = cells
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

func selectorNumberedName(name string, width, index int) string {
	suffix := fmt.Sprintf(" #%d", index+1)
	return render.Clip(selectorValue(name), width-render.Width(suffix), false, "…") + suffix
}

func (v *selectorView) drawTable(screen tcell.Screen, x, y, width, end int) {
	columnX := x + selectorNameX
	for _, col := range v.columns {
		printSelectorCell(screen, v.lang.Text(col.label), selectorHeaderStyle, columnX, y, col.width)
		columnX += col.width + selectorColumnGap
	}
	y++
	for i := v.first; i < end; i++ {
		nameStyle, detailStyle := v.drawGutter(screen, x, y, width, i, end)
		item := v.rows[v.visible[i]]
		printSelectorCell(screen, currentMark(item.ID, v.defaultID), detailStyle, x+selectorMarkerX, y, 1)
		columnX = x + selectorNameX
		for j, col := range v.columns {
			style := detailStyle
			switch col.label {
			case "Name":
				style = nameStyle
			case "Status":
				style = selectorStyle(uiFailure)
			}
			printSelectorCell(screen, v.cells[i][j], style, columnX, y, col.width)
			columnX += col.width + selectorColumnGap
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

func (v *selectorView) selectedFields() []detailField {
	item := v.rows[v.visible[v.current]]
	return []detailField{
		field("Name", item.Name), field("API Server", selectorServer(item)), field("Context", item.Context),
		field("Namespace", selectorNamespace(item, v.lang)), field("User", item.User),
		{"Status", selectorStatus(item, v.lang), uiFailure},
		field("Group", item.Group), field("Tags", strings.Join(item.Tags, ", ")),
	}
}

func (v *selectorView) fieldLine(f detailField) string {
	tr := v.lang.Text
	return tr(f.label) + tr(":") + tuiCopy(v.lang, " ", "") + selectorValue(f.value)
}

func (v *selectorView) drawSummary(screen tcell.Screen, x, y, width, height int) {
	tr := v.lang.Text
	title, hint := tr("Selected context"), tr("Tab Full details")
	heading := tview.Escape(hint)
	if render.Width(title+"  ·  "+hint) <= width-2 {
		heading = selectorStyle(uiHeading) + tview.Escape(title) + "[::-]  ·  " + heading
	}
	printSelectorLine(screen, heading, x+2, y, width-2)
	for _, f := range v.selectedFields() {
		if f.value == "" || f.label == "Group" || f.label == "Tags" || f.label == "Status" {
			continue
		}
		visible := false
		for i, col := range v.columns {
			if col.label != f.label {
				continue
			}
			shown, full := v.cells[v.current][i], selectorValue(f.value)
			// 序号本身不代表名称被截断。
			if shown == full || (f.label == "Name" && shown == full+fmt.Sprintf(" #%d", v.visible[v.current]+1)) {
				visible = true
			}
			break
		}
		if visible {
			continue
		}
		lines := tuiWrap(v.fieldLine(f), width-4)
		// 放不下的完整字段仍可在同一选中项的 Tab 详情中滚动查看。
		if len(lines) >= height {
			continue
		}
		for _, text := range lines {
			y++
			height--
			printSelectorCell(screen, text, "", x+4, y, width-4)
		}
	}
}

func (v *selectorView) drawPanel(screen tcell.Screen, x, y, width, height int) {
	screen.HideCursor()
	tr := v.lang.Text
	var lines []tuiNote
	add := func(text string, role uiRole) {
		for _, part := range tuiWrap(text, width-2) {
			lines = append(lines, tuiNote{part, role})
		}
	}
	title, footer := tr("Selected context"), tr("Tab Back")+"  "+tr("Esc Cancel")+"  "+tr("? Help")
	if v.panel == selectorHelp {
		title, footer = tr("Keyboard shortcuts"), tr("Esc Cancel")+"  "+tr("? Back")
		add(tr("Navigation"), uiHeading)
		add(tr("↑↓ / PgUp PgDn  Move or page"), uiPlain)
		add(tr("Home/End  First/last in the list"), uiPlain)
		add(tr("Enter Select"), uiPlain)
		add(tr("Tab Full details"), uiPlain)
		add(tr("Search and filters"), uiHeading)
		add(tr("/ Search or type to filter"), uiPlain)
		add(tr("Ctrl-U Clear and return to list"), uiPlain)
		add(tr("Close and quit"), uiHeading)
		add(tr("Esc / Ctrl-C  Cancel"), uiPlain)
	} else {
		for _, f := range v.selectedFields() {
			if f.value == "" && (f.label == "Status" || f.label == "Group" || f.label == "Tags") {
				continue
			}
			add(v.fieldLine(f), f.role)
		}
	}
	printSelectorCell(screen, title, selectorStyle(uiHeading), x, y, width)
	v.panelPage = height - 3
	v.panelLimit = max(0, len(lines)-v.panelPage)
	v.offset = min(v.offset, v.panelLimit)
	end := min(len(lines), v.offset+v.panelPage)
	for i, line := range lines[v.offset:end] {
		printSelectorCell(screen, line.text, selectorStyle(line.role), x+2, y+1+i, width-2)
	}
	if v.panelLimit > 0 {
		info := fmt.Sprintf("↑↓  %d–%d / %d", v.offset+1, end, len(lines))
		printSelectorCell(screen, info, "", x, y+height-2, width)
	}
	printSelectorCell(screen, footer, "", x, y+height-1, width)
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
	case uiFailure:
		if !plainColors() {
			return "[red]"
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
