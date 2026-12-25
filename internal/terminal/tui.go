package terminal

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
	"github.com/rivo/tview"
	"golang.org/x/term"
)

const (
	tuiMinWidth, tuiMinHeight = 36, 12
	tuiHeaderRows, tuiKeyRows = 2, 1
	tuiMinCatalogTableRows    = 2 // 固定表头与一条实际记录。
)

type terminalUI struct {
	backend         app
	theme           tuiTheme
	screen          *tview.Application
	activeScreen    tcell.Screen
	ttyFD           int
	restoreTerminal func() error
	terminalErr     error
	pages           *tview.Pages
	sidebar         *tview.Table
	table           *tview.Table
	sideAction      []tuiAction

	header, filter, details, legend, keys *tview.TextView
	root, body, catalog                   *tview.Flex
	filterRows, legendRows                int
	rows, visible                         []directory.Item
	checked                               map[string]catalog.Entry
	rowIndex                              map[int]int
	rowFocus, sideFocus                   int
	query, group, probeStatus             string
	globalID                              string
	switchScope                           string
	width, height, innerWidth             int
	sideVisible, tooSmall                 bool

	notice, busyNotice tuiNote
	cancelled          bool
	busy               bool
	cancelBusy         func()
	dialogKey          func(*tcell.EventKey) *tcell.EventKey
	returnFocus        tview.Primitive
}

func (a app) tui() error {
	hint := tuiCopy(a.lang, "Use kubenav ls to browse entries or kubenav --help for commands.", "可用 kubenav ls 查看条目，或用 kubenav --help 查看命令。")
	// 全屏接管的是进程的终端，不是任意实现了 Fd 的 writer。
	if !a.terminal || !isTerminal(a.out) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(a.console.out, hint)
		return errors.New(a.lang.Text("tui requires an interactive terminal"))
	}
	ui, err := newTerminalUI(a)
	if err != nil {
		return err
	}
	// 必须在 Run 切换到全屏原始模式之前保存控制终端，不能依赖暂停后的状态。
	// 没有可用快照时只禁止认证交接，不影响其他操作。
	if tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		defer tty.Close()
		fd := int(tty.Fd())
		if state, err := term.GetState(fd); err == nil {
			ui.ttyFD = fd
			ui.restoreTerminal = func() error { return restoreSSHState(fd, state) }
		}
	}
	err = ui.screen.Run()
	if ui.terminalErr != nil && ui.restoreTerminal != nil {
		// 恢复失败后已停止全屏事件循环，退出前再尝试恢复一次。
		_ = ui.restoreTerminal()
		return ui.terminalErr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", hint, err)
	}
	return nil
}

func newTerminalUI(a app) (*terminalUI, error) {
	u := &terminalUI{backend: a, theme: tuiTheme{plainColors()}, screen: tview.NewApplication().EnablePaste(true),
		pages: tview.NewPages(), checked: make(map[string]catalog.Entry), rowFocus: -1, sideFocus: -1}
	u.pages.SetBackgroundColor(tcell.ColorDefault)
	u.header, u.filter, u.details, u.legend, u.keys = tuiText(), tuiText(), tuiText(), tuiText(), tuiText()
	u.table = tuiTable().SetFixed(1, 0)
	u.sideAction = []tuiAction{
		{"Catalog", 'l', func() { u.focus(u.table) }},
		{"Import", 'a', u.importSources},
		{"Refresh source", 'R', u.refreshSource},
		{"Current context", 'c', u.currentContext},
		{"Backup", 'b', u.backup},
		{"Restore", 'r', u.restore},
		{"Help", '?', u.help},
		{"Quit", 'q', u.screen.Stop},
	}
	u.sidebar = tuiTable().SetFixed(1, 0)
	u.sidebar.SetCell(0, 0, tuiCell("  "+u.theme.paint(a.lang.Text("Actions"), uiHeading)).SetSelectable(false))
	for i := range u.sideAction {
		u.sidebar.SetCell(i+1, 0, tuiCell(u.sideLine(i+1, false)))
	}
	u.sidebar.Select(1, 0)
	u.sidebar.SetSelectionChangedFunc(func(_, _ int) { u.renderFocus() })
	u.sidebar.SetSelectedFunc(func(row, _ int) {
		if row > 0 && row <= len(u.sideAction) {
			u.sideAction[row-1].run()
		}
	})
	u.table.SetSelectionChangedFunc(func(_, _ int) {
		u.renderFocus()
		u.renderDetails()
		u.renderKeys()
	})
	u.table.SetSelectedFunc(func(_, _ int) { u.inspect() })

	u.catalog = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(u.filter, 1, 0, false).
		AddItem(u.table, 0, 1, true).
		AddItem(u.legend, 1, 0, false).
		AddItem(u.details, 2, 0, false)
	u.body = tview.NewFlex().AddItem(u.sidebar, 0, 0, false).AddItem(nil, 0, 0, false).
		AddItem(u.catalog, 0, 1, true)
	u.body.SetBackgroundColor(tcell.ColorDefault)
	u.catalog.SetBackgroundColor(tcell.ColorDefault)
	u.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(u.header, tuiHeaderRows, 0, false).AddItem(u.body, 0, 1, true).AddItem(u.keys, tuiKeyRows, 0, false)
	u.root.SetBackgroundColor(tcell.ColorDefault)
	u.root.SetBorderPadding(0, 0, 1, 1)
	u.pages.AddPage("catalog", u.root, true, true)
	small := tuiText().SetWrap(true).SetWordWrap(true)
	small.SetText(u.theme.paint(tuiCopy(a.lang, "Enlarge the terminal (at least 36 × 12).", "请放大终端（至少 36 列 × 12 行）。"), uiHeading))
	u.screen.SetRoot(u.pages, true).SetFocus(u.table).SetInputCapture(u.key)
	u.screen.SetBeforeDrawFunc(func(s tcell.Screen) bool {
		if u.terminalErr != nil {
			return true
		}
		u.activeScreen = s
		width, height := s.Size()
		u.resize(width, height)
		if u.tooSmall {
			// 不替换底下的焦点或弹窗，也不绘制藏在提示后面的控件。
			s.HideCursor()
			small.SetRect(0, 0, width, height)
			small.Draw(s)
			return true
		}
		return false
	})
	return u, u.reload(nil)
}

func (u *terminalUI) resize(width, height int) {
	if width == u.width && height == u.height {
		return
	}
	u.width, u.height = width, height
	u.tooSmall = width < tuiMinWidth || height < tuiMinHeight
	if u.tooSmall {
		return
	}
	u.sideVisible = width >= uiWide
	sideWidth, gap := 0, 0
	if u.sideVisible {
		sideWidth, gap = 20, 2
	} else if u.sidebar.HasFocus() {
		// BeforeDraw 持有 Application 锁，焦点切换必须排到本帧之后。
		go u.screen.QueueUpdateDraw(func() {
			if !u.sideVisible && !u.tooSmall && u.sidebar.HasFocus() {
				u.focus(u.table)
			}
		})
	}
	u.body.ResizeItem(u.sidebar, sideWidth, 0).ResizeItem(nil, gap, 0)
	u.innerWidth = width - sideWidth - gap - 2
	u.renderRows(nil)
}

func (u *terminalUI) focus(p tview.Primitive) {
	u.screen.SetFocus(p)
	u.renderFocus()
	u.renderFilters(max(u.innerWidth, 34))
	u.renderKeys()
}

type tuiAction struct {
	title string
	key   rune
	run   func()
}

func (u *terminalUI) sideLine(row int, focused bool) string {
	action := u.sideAction[row-1]
	return u.theme.cursor(focused) + string(action.key) + "  " +
		u.theme.paint(render.Clip(u.backend.lang.Text(action.title), 15, false, "…"), uiPlain)
}

func (u *terminalUI) renderFocus() {
	if row := u.sideFocus; row > 0 {
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, false))
	}
	u.sideFocus = -1
	sideRole := uiHeading
	if row, _ := u.sidebar.GetSelection(); u.sideVisible && u.sidebar.HasFocus() && row > 0 {
		u.sideFocus = row
		sideRole = uiFocus
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, true))
	}
	u.sidebar.GetCell(0, 0).SetText("  " + u.theme.paint(u.backend.lang.Text("Actions"), sideRole))
	if u.rowFocus > 0 {
		cell := u.table.GetCell(u.rowFocus, 0)
		cell.SetText(u.theme.cursor(false) + cell.GetReference().(string))
	}
	u.rowFocus = -1
	if row, _ := u.table.GetSelection(); u.table.HasFocus() {
		if _, ok := u.rowIndex[row]; ok {
			u.rowFocus = row
			cell := u.table.GetCell(row, 0)
			cell.SetText(u.theme.cursor(true) + cell.GetReference().(string))
		}
	}
}

func (u *terminalUI) renderKeys() {
	lang := u.backend.lang
	width := max(u.width-2, 1)
	note := u.notice
	var text string
	switch {
	case u.dialogKey != nil:
		// 弹窗有自己的操作提示；只有已完成的结果可以与弹窗同时展示。
		if !u.busy {
			text = note.text
		}
	case u.busy:
		note = u.busyNotice
		text = note.text
		if u.cancelBusy != nil {
			hint := lang.Text("  Esc Cancel operation")
			text = render.Clip(display(text), max(1, width-render.Width(hint)), false, "…") + hint
		}
	case note.text != "":
		text = note.text
	case u.cancelled:
		text = tuiCopy(lang, "Cancelled.", "已取消。")
		const gap = "  ·  "
		if keys := u.navigationKeys(width - render.Width(text+gap)); keys != "" {
			text += gap + keys
		}
	default:
		text = u.navigationKeys(width)
	}
	u.keys.SetText(u.theme.paint(render.Clip(display(text), width, false, "…"), note.role))
}

func (u *terminalUI) navigationKeys(width int) string {
	lang := u.backend.lang
	tr := lang.Text
	var keys []string
	if u.sideVisible && u.sidebar.HasFocus() {
		keys = []string{tuiCopy(lang, "Enter Open", "Enter 打开"), tuiCopy(lang, "Tab Catalog", "Tab 目录"), tr("? Help")}
	} else {
		item, visible := u.selected()
		var optional []string
		switch {
		case len(u.checked) > 0:
			if visible {
				keys = append(keys, tr("Space Toggle"))
			}
			keys = append(keys, tr("E Batch edit"), tr("? Help"))
			optional = append(optional, tr("X Clear checks"))
			if visible {
				optional = append(optional, tr("Enter Details"))
			}
		case visible:
			keys = append(keys, tr("Enter Details"), tr("Space Check"), tr("? Help"))
			withSearch := []string{tr("Enter Details"), tr("/ Search"), tr("? Help"), tr("Space Check")}
			if render.Width(strings.Join(withSearch, "  ")) <= width {
				keys = withSearch
			}
		default:
			keys = append(keys, tr("/ Search"), tuiCopy(lang, "a Import", "a 导入"), tr("? Help"))
		}
		if visible && item.ConfigProblem != nil {
			optional = append(optional, tr("F Repair"))
		}
		if u.query != "" || u.group != "" || u.probeStatus != "" {
			optional = append(optional, tr("x Clear filters"))
		}
		if u.sideVisible {
			optional = append(optional, tr("Tab Actions"))
		}
		if len(u.checked) > 0 {
			optional = append(optional, tr("/ Search"))
		}
		keys = append(keys, optional...)
	}
	var text string
	for _, key := range keys {
		next := key
		if text != "" {
			next = text + "  " + key
		}
		if render.Width(next) <= width {
			text = next
		}
	}
	return text
}

func (u *terminalUI) key(event *tcell.EventKey) *tcell.EventKey {
	if u.tooSmall {
		switch {
		case event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC:
		case !u.busy && u.dialogKey == nil && event.Key() == tcell.KeyRune && event.Rune() == 'q':
		default:
			return nil
		}
	}
	if u.dialogKey != nil {
		if event.Key() == tcell.KeyCtrlC {
			event = tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)
		}
		return u.dialogKey(event)
	}
	if u.busy {
		if u.cancelBusy != nil && (event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC) {
			u.cancelBusy()
			u.cancelBusy = nil
			u.setBusy(tuiCopy(u.backend.lang, "Cancelling request…", "正在取消请求…"))
		}
		return nil
	}
	if !u.sideVisible && u.sidebar.HasFocus() {
		u.focus(u.table)
	}
	u.clearNotice()
	u.renderKeys()
	switch event.Key() {
	case tcell.KeyTab, tcell.KeyBacktab:
		switch {
		case u.sidebar.HasFocus():
			u.focus(u.table)
		case u.sideVisible:
			u.focus(u.sidebar)
		}
	case tcell.KeyLeft:
		if u.sideVisible {
			u.focus(u.sidebar)
		}
	case tcell.KeyRight:
		u.focus(u.table)
	case tcell.KeyEscape, tcell.KeyCtrlC:
		u.screen.Stop()
	case tcell.KeyRune:
		switch event.Rune() {
		case 'q':
			u.screen.Stop()
		case '?':
			u.help()
		case '/':
			u.setFilter("Search names, groups and tags", &u.query)
		case 'g':
			u.setFilter("Filter by exact group", &u.group)
		case 's':
			u.selectProbeStatus()
		case 'x':
			u.query, u.group, u.probeStatus = "", "", ""
			u.renderRows(nil)
		case 'a':
			u.importSources()
		case 'R':
			u.refreshSource()
		case 'F':
			u.repairSelected()
		case 'c':
			u.currentContext()
		case 'b':
			u.backup()
		case 'r':
			u.restore()
		case 'e':
			u.editSelected()
		case ' ':
			if u.table.HasFocus() {
				u.toggleChecked()
			}
		case 'E':
			if u.table.HasFocus() {
				u.editChecked()
			}
		case 'X':
			if u.table.HasFocus() && len(u.checked) > 0 {
				clear(u.checked)
				u.renderRows(nil)
			}
		case 'u':
			u.switchSelected()
		case 'p':
			u.probeSelected()
		case 'P':
			u.probeCatalog()
		case 'd':
			u.removeSelected()
		default:
			return event
		}
	default:
		return event
	}
	return nil
}

func (u *terminalUI) setFilter(label string, value *string) {
	u.input(label, strings.TrimSpace(u.backend.lang.Text(" (empty clears the filter)")), *value, func(text string, err error) {
		if err == nil {
			*value = text
			u.renderRows(nil)
		} else {
			u.showCancelled()
		}
	})
}

func (u *terminalUI) selectProbeStatus() {
	statuses := append([]string{""}, locale.ProbeStatuses()...)
	labels := []string{u.backend.lang.Text("All probe statuses")}
	for _, status := range statuses[1:] {
		labels = append(labels, u.backend.lang.Text(status))
	}
	u.pickDialog("Filter by exact probe status", labels, max(0, slices.Index(statuses, u.probeStatus)), func(index int, err error) {
		if err == nil {
			u.probeStatus = statuses[index]
			u.renderRows(nil)
		} else {
			u.showCancelled()
		}
	})
}

func (u *terminalUI) inspect() {
	selected, ok := u.selected()
	if !ok {
		return
	}
	u.runTask("Context details", func() (tuiOutcome, error) {
		item, err := u.backend.directory.Item(selected.ID)
		if err != nil {
			return tuiOutcome{reload: true}, err
		}
		// 详情和返回后的目录必须使用同一份快照，不能再读一次覆盖用户看到的目标。
		u.screen.QueueUpdateDraw(func() {
			for i := range u.rows {
				if u.rows[i].ID == item.ID {
					u.rows[i] = item
					break
				}
			}
			u.renderRows([]string{item.ID})
			if current, ok := u.selected(); !ok || current.ID != item.ID {
				err = errors.New("switch target changed; select it again")
			}
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		return tuiOutcome{doc: tuiFields(item.Name, u.entryFields(item)...)}, nil
	})
}

func (u *terminalUI) help() {
	l := u.backend.lang
	u.message("Keyboard shortcuts", tuiDocument{
		{title: tuiCopy(l, "Navigation", "导航"), fields: []detailField{
			field("Tab / ← →", tuiCopy(l, "Move between actions and catalog (wide screens)", "在操作栏和目录之间切换（宽屏）")),
			field("↑ ↓ / PgUp PgDn", tuiCopy(l, "Move or scroll", "移动或翻页")),
			field("Enter", tuiCopy(l, "Open details or activate the selected action", "打开详情或执行所选操作")),
		}},
		{title: tuiCopy(l, "Search and filters", "搜索与筛选"), fields: []detailField{
			field("/", tuiCopy(l, "Search names, groups and tags", "搜索名称、分组和标签")),
			field("g / s / x", tuiCopy(l, "Filter group / filter probe status / clear filters", "筛选分组 / 筛选探测状态 / 清除筛选")),
		}},
		{title: tuiCopy(l, "Entries", "条目"), fields: []detailField{
			field("c", l.Text("Current context")),
			field("e / u / d", tuiCopy(l, "Edit / switch session or default / delete", "编辑 / 切换会话或全局默认 / 删除")),
			field("p / P", tuiCopy(l, "Probe selected / probe all", "探测所选条目 / 探测全部")),
			field("R", l.Text("Refresh source")),
			field("F", l.Text("Repair damaged entry")),
		}, notes: []tuiNote{{l.Text("* = global default"), uiPlain}}},
		{title: l.Text("Batch selection"), fields: []detailField{
			field("Space", l.Text("Check or uncheck the focused entry")),
			field("E", l.Text("Batch edit checked entries, including entries hidden by filters")),
			field("X", l.Text("Clear checked entries without clearing filters")),
		}},
		{title: tuiCopy(l, "Library", "配置库"), fields: []detailField{
			field("a / b / r", tuiCopy(l, "Import / backup / restore", "导入 / 备份 / 恢复")),
		}},
		{title: tuiCopy(l, "Close and quit", "关闭与退出"), fields: []detailField{
			field("?", l.Text("Help")),
			field("Esc / Ctrl-C", tuiCopy(l, "Close, cancel or quit", "关闭、取消或退出")),
			field("q", l.Text("Quit")),
		}},
	})
}
