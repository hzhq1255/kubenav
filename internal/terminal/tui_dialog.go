package terminal

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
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
	style := tcell.StyleDefault.Foreground(p.theme.color(uiFocus))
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
	title := render.Clip(display(p.title), w-6, false, "…")
	tview.Print(screen, p.theme.paint(" "+title+" ", uiHeading), x+2, y, w-4, tview.AlignLeft, tcell.ColorDefault)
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
	u.pages.AddPage("dialog", centeredDialog{frame, height, resize, u.backend.lang.Text(title), u.theme}, true, true)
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
	return tuiText().SetText(u.theme.paint(text, uiPlain))
}

func (u *terminalUI) message(title string, doc tuiDocument) {
	body, resize := u.document(doc)
	text := tuiCopy(u.backend.lang, "Enter / Esc Close  ·  ↑↓ / PgUp PgDn Scroll", "Enter / Esc 关闭  ·  ↑↓ / PgUp PgDn 翻页")
	hint := u.footer(text)
	layout := tuiDialogLayout().AddItem(body, 0, 1, true).AddItem(hint, 1, 0, false)
	u.dialog(title, layout, 20, func(w int) {
		resize(w)
		hint.SetText(u.theme.paint(strings.Join(tuiWrap(text, w), "\n"), uiPlain))
		layout.ResizeItem(hint, len(tuiWrap(text, w)), 0)
	}, func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyEnter:
			u.closeDialog()
			return nil
		}
		return event
	})
}

func interact[T any](u *terminalUI, show func(func(T, error))) (T, error) {
	return interactContext(context.Background(), u, show)
}

func interactContext[T any](ctx context.Context, u *terminalUI, show func(func(T, error))) (T, error) {
	type reply struct {
		value T
		err   error
	}
	answer := make(chan reply, 1)
	// 仅事件循环读写 pending。取消与按键同时到达时，已提交的答复不会重复关窗。
	pending := false
	u.screen.QueueUpdateDraw(func() {
		if ctx.Err() != nil {
			return
		}
		pending = true
		show(func(value T, err error) {
			pending = false
			answer <- reply{value, err}
		})
	})
	select {
	case result := <-answer:
		return result.value, result.err
	case <-ctx.Done():
		u.screen.QueueUpdateDraw(func() {
			if pending {
				u.closeDialog()
			}
		})
		var zero T
		return zero, ctx.Err()
	}
}

func (u *terminalUI) ask(title, prompt string) (string, error) {
	return interact(u, func(done func(string, error)) { u.input(title, prompt, "", done) })
}

func (u *terminalUI) askRaw(title, prompt string) (string, error) {
	return interact(u, func(done func(string, error)) { u.inputRaw(title, prompt, "", done) })
}

func (u *terminalUI) confirm(title string, doc tuiDocument, question, action, risk string) error {
	accepted, err := interact(u, func(done func(bool, error)) {
		u.confirmDialog(title, doc, question, action, risk, done)
	})
	if !accepted && err == nil {
		return errCancelled
	}
	return err
}

func (u *terminalUI) editMetadata(context string, metadata *catalog.Metadata, values suggestions) error {
	edited, err := interact(u, func(done func(catalog.Metadata, error)) {
		// 读取已结束；等待用户编辑时保留任务互斥，只清除进度提示。
		u.setBusy("")
		u.metadataDialog(context, *metadata, values, done)
	})
	if err == nil {
		*metadata = edited
	}
	return err
}
