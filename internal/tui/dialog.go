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
	height   int
	resize   func(width int)
	title    string
	theme    tuiTheme
	measure  func(int) (int, int)
	backdrop *tview.Box
}

func (p centeredDialog) Draw(screen tcell.Screen) {
	x, y, width, height := p.GetRect()
	// 整屏清除底层目录，防止宽字符的续格覆盖弹窗左边框。
	p.backdrop.SetRect(x, y, width, height)
	p.backdrop.Draw(screen)
	w, h := min(dialogWidth, width), min(p.height, height)
	if p.measure != nil {
		w, h = p.measure(width)
		h = min(height, h)
	}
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
	screen.SetContent(x, y, '╭', nil, style)
	screen.SetContent(x+w-1, y, '╮', nil, style)
	screen.SetContent(x, y+h-1, '╰', nil, style)
	screen.SetContent(x+w-1, y+h-1, '╯', nil, style)
	title := render.Clip(presentation.Display(p.title), w-6, false, "…")
	prefix := presentation.TitlePrefix(title, w-6)
	heading := p.theme.tone(presentation.GroupColor, prefix) + p.theme.paint(title, presentation.Heading)
	tview.Print(screen, " "+heading+" ", x+2, y, w-4, tview.AlignLeft, tcell.ColorDefault)
}

func (u *terminalUI) dialog(title string, content tview.Primitive, height int, resize func(int), key func(*tcell.EventKey) *tcell.EventKey) {
	u.openDialog(centeredDialog{height: height, resize: resize, title: u.backend.Lang.Text(title)}, content, key)
}

func (u *terminalUI) openDialog(panel centeredDialog, content tview.Primitive, key func(*tcell.EventKey) *tcell.EventKey) {
	if u.dialogKey == nil {
		u.returnFocus = u.screen.GetFocus()
	}
	u.addPanel("dialog", panel, content, key)
}

func (u *terminalUI) addPanel(page string, panel centeredDialog, content tview.Primitive, key func(*tcell.EventKey) *tcell.EventKey) {
	frame := tview.NewFlex().AddItem(content, 0, 1, true)
	// Flex 默认不擦除底层内容；遮住背景时必须填满边框和内边距，
	// 避免底层的宽字符跨进弹窗正文。
	frame.Box = tview.NewBox()
	frame.SetBorderPadding(1, 1, 2, 2).SetBackgroundColor(tcell.ColorDefault)
	u.dialogKey = key
	panel.Primitive, panel.theme = frame, u.theme
	panel.backdrop = tview.NewBox().SetBackgroundColor(tcell.ColorDefault)
	u.pages.AddPage(page, panel, true, true)
	u.focus(frame)
}

func (u *terminalUI) closeDialog() {
	u.dialogKey = nil
	// 后台读取被取消时，表单上的只读详情也必须关闭。
	u.pages.RemovePage("details")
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
	return tuiText().SetText(u.theme.footerKeys(text))
}

func (u *terminalUI) message(title string, doc tuiDocument) {
	u.showDocument(title, doc, false)
}

func (u *terminalUI) showDocument(title string, doc tuiDocument, overForm bool) {
	body, resize := u.document(doc)
	text := u.backend.Lang.Text("Enter / Esc Close  ·  ↑↓ / PgUp PgDn Scroll")
	hint := u.footer(text)
	layout := tuiDialogLayout().AddItem(body, 0, 1, true).AddItem(hint, 1, 0, false)
	// 只读详情按字段实宽和折行数排版；确认框的输入和按钮仍使用原有尺寸。
	want := max(64, render.Width(text)+4)
	for _, section := range doc {
		want = max(want, render.Width(presentation.Display(section.title))+4)
		for _, field := range section.fields {
			want = max(want, render.Width(u.label(field.Label)+presentation.Display(field.Value))+6)
		}
		for _, note := range section.notes {
			want = max(want, render.Width(presentation.Display(note.Text))+6)
		}
	}
	last, rows := 0, 0
	measure := func(width int) (int, int) {
		card := min(presentation.FrameWidth(width), want)
		if len(doc) > 0 && doc[0].shortcuts {
			card = min(presentation.FrameWidth(width), 128)
		}
		if card != last {
			last = card
			w := max(2, card-4)
			resize(w)
			lines := []string{text}
			if render.Width(text) > w {
				lines = strings.Split(text, "  ·  ")
			}
			hint.SetText(u.theme.footerKeys(strings.Join(lines, "\n")))
			layout.ResizeItem(hint, len(lines), 0)
			rows = 3 + strings.Count(body.GetText(false), "\n") + len(lines)
		}
		return card, rows
	}
	panel := centeredDialog{title: u.backend.Lang.Text(title), measure: measure}
	closePanel := func() {
		u.closeDialog()
		if !u.catalogStale {
			u.syncDefault()
		}
	}
	if overForm {
		// 保留原表单、光标与勾选。详情里的 Enter 只关闭详情。
		key, focus := u.dialogKey, u.screen.GetFocus()
		closePanel = func() {
			u.pages.RemovePage("details")
			u.dialogKey = key
			u.focus(focus)
		}
	}
	handle := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyEnter:
			closePanel()
			return nil
		}
		return event
	}
	if overForm {
		u.addPanel("details", panel, layout, handle)
	} else {
		u.openDialog(panel, layout, handle)
	}
}
