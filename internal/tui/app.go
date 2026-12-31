package tui

import (
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
	"golang.org/x/term"
)

const (
	tuiMinWidth, tuiMinHeight = 36, 12
	tuiHeaderRows, tuiKeyRows = 2, 1
	tuiMinCatalogTableRows    = 2 // 固定表头与一条实际记录。
)

type terminalUI struct {
	backend         Backend
	theme           tuiTheme
	screen          *tview.Application
	activeScreen    tcell.Screen
	ttyFD           int
	restoreTerminal func() error
	terminalErr     error
	pages           *tview.Pages
	sidebar         *catalogTable
	table           *catalogTable
	sideAction      []tuiAction

	header, filter, details, legend, keys *tview.TextView
	root, body, catalog                   *tview.Flex
	filterRows, legendRows                int
	headerRows, keyRows, frameWidth       int
	rows, visible                         []environment.Item
	checked                               map[string]model.Entry
	rowIndex                              map[int]int
	rowFocus, sideFocus                   int
	query, group, probeStatus             string
	globalID                              string
	switchScope                           string
	width, height, innerWidth             int
	sideVisible, tooSmall                 bool
	restoredAt                            time.Time
	catalogStale                          bool
	reloadFocus                           []string

	notice, busyNotice presentation.Note
	cancelled          bool
	busy               bool
	cancelBusy         func()
	dialogKey          func(*tcell.EventKey) *tcell.EventKey
	returnFocus        tview.Primitive
}

// Run 在调用方完成 TTY 检查后接管终端。交接给 SSH 前后均须恢复原始状态。
func Run(backend Backend, hint string, restore func(int, *term.State) error) error {
	ui, err := newTerminalUI(backend)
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
			ui.restoreTerminal = func() error { return restore(fd, state) }
		}
	}
	err = ui.screen.Run()
	if ui.terminalErr != nil && ui.restoreTerminal != nil {
		// 恢复失败后已停止全屏事件循环，退出前再尝试恢复一次。
		_ = ui.restoreTerminal()
		return ui.terminalErr
	}
	if err != nil {
		return errs.Wrap(err, hint)
	}
	return nil
}

func newTerminalUI(a Backend) (*terminalUI, error) {
	u := &terminalUI{backend: a, theme: tuiTheme{presentation.PlainColors()}, screen: tview.NewApplication().EnablePaste(true),
		pages: tview.NewPages(), checked: make(map[string]model.Entry), rowFocus: -1, sideFocus: -1}
	u.pages.SetBackgroundColor(tcell.ColorDefault)
	u.header, u.filter, u.details, u.legend, u.keys = tuiText(), tuiText(), tuiText(), tuiText(), tuiText()
	u.table = &catalogTable{tuiTable().SetFixed(1, 0), &u.theme}
	u.sideAction = []tuiAction{
		{"Catalog", 'l', func() { u.focus(u.table) }},
		{"Import", 'a', u.importSources},
		{"Refresh source", 'R', u.refreshSource},
		{"Current context", 'c', u.currentContext},
		{"Backup", 'b', u.backup},
		{"Restore", 'r', u.restore},
		{"Help", '?', u.showHelp},
		{"Quit", 'q', u.screen.Stop},
	}
	u.sidebar = &catalogTable{tuiTable().SetFixed(1, 0), &u.theme}
	u.sidebar.SetCell(0, 0, tuiCell("  "+u.theme.paint(a.Lang.Text("Actions"), presentation.Heading)).SetSelectable(false))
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
	u.pages.AddPage("catalog", u.root, true, true)
	small := tuiText().SetWrap(true).SetWordWrap(true)
	small.SetText(u.theme.paint(a.Lang.Text("Enlarge the terminal (at least 36 × 12)."), presentation.Heading))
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
	heightOnly := width == u.width && !u.tooSmall
	u.width, u.height = width, height
	wasSmall := u.tooSmall
	u.tooSmall = width < tuiMinWidth || height < tuiMinHeight
	if u.tooSmall {
		return
	}
	if wasSmall {
		u.restoredAt = time.Now()
	}
	u.sideVisible = width >= presentation.Wide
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
	u.frameWidth = min(width-2, presentation.FrameWidth(width))
	left := (width - u.frameWidth) / 2
	u.header.SetBorderPadding(0, 0, left, width-u.frameWidth-left)
	u.body.SetBorderPadding(0, 0, left, width-u.frameWidth-left)
	u.headerRows, u.keyRows = tuiHeaderRows, tuiKeyRows
	if height >= 18 {
		u.headerRows, u.keyRows = 6, 2
	}
	u.root.ResizeItem(u.header, u.headerRows, 0).ResizeItem(u.keys, u.keyRows, 0)
	u.innerWidth = u.frameWidth - sideWidth - gap
	if heightOnly && len(u.visible) > 0 {
		// 表格内容与宽度未变，重新定位选中行并按新高度分配标题、图例和详情。
		u.renderCatalogHeader()
		// 取消表格自动跟随末行，否则从全量可见缩到一页时首行焦点会滚出视口。
		u.table.SetOffset(u.table.GetOffset())
		u.table.Select(u.table.GetSelection())
		u.renderCatalogHeight()
		return
	}
	u.renderRows(nil)
}

// 连续缩放时按键可能先于重绘事件到达，不能按上一帧的尺寸提交操作。
func (u *terminalUI) belowMinimum() bool {
	if u.tooSmall {
		return true
	}
	if u.activeScreen != nil {
		w, h := u.activeScreen.Size()
		if w < tuiMinWidth || h < tuiMinHeight {
			return true
		}
	}
	if u.restoreTerminal != nil {
		w, h, err := term.GetSize(u.ttyFD)
		return err == nil && (w < tuiMinWidth || h < tuiMinHeight)
	}
	return false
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
	return u.theme.directoryCursor(focused) + u.theme.tone(presentation.Accent, string(action.key)) + "  " +
		u.theme.paint(render.Clip(u.backend.Lang.Text(action.title), 14, false, "…"), presentation.Plain)
}

func (u *terminalUI) renderFocus() {
	if row := u.sideFocus; row > 0 {
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, false))
	}
	u.sideFocus = -1
	sideRole := presentation.Heading
	if row, _ := u.sidebar.GetSelection(); u.sideVisible && u.sidebar.HasFocus() && row > 0 {
		u.sideFocus = row
		sideRole = presentation.Focus
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, true))
	}
	u.sidebar.GetCell(0, 0).SetText("   " + u.theme.paint(u.backend.Lang.Text("Actions"), sideRole))
	if u.rowFocus > 0 {
		cell := u.table.GetCell(u.rowFocus, 0)
		cell.SetText(u.theme.directoryCursor(false) + cell.GetReference().(string))
	}
	u.rowFocus = -1
	if row, _ := u.table.GetSelection(); u.table.HasFocus() {
		if _, ok := u.rowIndex[row]; ok {
			u.rowFocus = row
			cell := u.table.GetCell(row, 0)
			cell.SetText(u.theme.directoryCursor(true) + cell.GetReference().(string))
		}
	}
}
