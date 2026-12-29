package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

const dialogWidth = 86

type centeredDialog struct {
	tview.Primitive
	height int
	resize func(width int)
	title  string
	theme  tuiTheme
}

func (p centeredDialog) Draw(screen tcell.Screen) {
	x, y, width, height := p.GetRect()
	w, h := min(dialogWidth, width), min(p.height, height)
	p.SetRect(x+(width-w)/2, y+(height-h)/2, w, h)
	if p.resize != nil {
		p.resize(w - 4)
	}
	p.Primitive.Draw(screen)
	x, y, _, _ = p.GetRect()
	style := tcell.StyleDefault.Foreground(p.theme.color(presentation.Focus))
	for col := 1; col < w-1; col++ {
		screen.SetContent(x+col, y, '─', nil, style)
		screen.SetContent(x+col, y+h-1, '─', nil, style)
	}
	for row := 1; row < h-1; row++ {
		screen.SetContent(x, y+row, '│', nil, style)
		screen.SetContent(x+w-1, y+row, '│', nil, style)
	}
	screen.SetContent(x, y, '┌', nil, style)
	screen.SetContent(x+w-1, y, '┐', nil, style)
	screen.SetContent(x, y+h-1, '└', nil, style)
	screen.SetContent(x+w-1, y+h-1, '┘', nil, style)
	title := render.Clip(presentation.Display(p.title), w-6, false, "…")
	tview.Print(screen, p.theme.paint(" "+title+" ", presentation.Heading), x+2, y, w-4, tview.AlignLeft, tcell.ColorDefault)
}

func (u *terminalUI) dialog(title string, content tview.Primitive, height int, resize func(int), key func(*tcell.EventKey) *tcell.EventKey) {
	if u.dialogKey == nil {
		u.returnFocus = u.screen.GetFocus()
	}
	frame := tview.NewFlex().AddItem(content, 0, 1, true)
	// Flex 默认不擦除底层内容；遮住背景时必须填满边框和内边距，
	// 避免底层的宽字符跨进弹窗正文。
	frame.Box = tview.NewBox()
	frame.SetBorderPadding(1, 1, 2, 2).SetBackgroundColor(tcell.ColorDefault)
	u.dialogKey = key
	u.pages.AddPage("dialog", centeredDialog{frame, height, resize, u.backend.Lang.Text(title), u.theme}, true, true)
	u.focus(frame)
}

func (u *terminalUI) closeDialog() {
	u.dialogKey = nil
	u.pages.RemovePage("dialog")
	focus := u.returnFocus
	u.returnFocus = nil
	if focus == nil || (focus == u.sidebar && !u.sideVisible) {
		focus = u.table
	}
	u.focus(focus)
}

func tuiDialogLayout() *tview.Flex {
	flex := tview.NewFlex().SetDirection(tview.FlexRow)
	flex.SetBackgroundColor(tcell.ColorDefault)
	return flex
}

func (u *terminalUI) document(doc tuiDocument) (*tview.TextView, func(int)) {
	body := tuiText().SetScrollable(true)
	lastWidth := 0
	return body, func(width int) {
		if width == lastWidth {
			return
		}
		lastWidth = width
		row, _ := body.GetScrollOffset()
		body.SetText(u.documentText(doc, width)).ScrollTo(row, 0)
	}
}

func (u *terminalUI) footer(text string) *tview.TextView {
	return tuiText().SetText(u.theme.paint(text, presentation.Plain))
}

func (u *terminalUI) message(title string, doc tuiDocument) {
	body, resize := u.document(doc)
	text := presentation.Bilingual(u.backend.Lang, "Enter / Esc Close  ·  ↑↓ / PgUp PgDn Scroll", "Enter / Esc 关闭  ·  ↑↓ / PgUp PgDn 翻页")
	hint := u.footer(text)
	layout := tuiDialogLayout().AddItem(body, 0, 1, true).AddItem(hint, 1, 0, false)
	u.dialog(title, layout, 20, func(w int) {
		resize(w)
		hint.SetText(u.theme.paint(strings.Join(presentation.Wrap(text, w), "\n"), presentation.Plain))
		layout.ResizeItem(hint, len(presentation.Wrap(text, w)), 0)
	}, func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyEnter:
			u.closeDialog()
			return nil
		}
		return event
	})
}
