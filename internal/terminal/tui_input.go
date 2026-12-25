package terminal

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (u *terminalUI) textField(label, initial string) *tview.InputField {
	f := tview.NewInputField().SetFieldWidth(0).SetText(initial).SetLabel(tview.Escape(label)).
		SetPlaceholderStyle(tcell.StyleDefault).
		SetAutocompleteUseTags(false).
		SetAutocompleteStyles(tcell.ColorDefault, tcell.StyleDefault, tcell.StyleDefault.Bold(true))
	// 外层 Box 和内层 TextArea 各自绘制背景，标签继承内层背景。
	f.SetFormAttributes(0, u.theme.color(uiFocus), tcell.ColorDefault, tcell.ColorDefault, tcell.ColorDefault)
	f.SetBackgroundColor(tcell.ColorDefault)
	return f
}

func (u *terminalUI) input(title, prompt, initial string, done func(string, error)) {
	u.inputRaw(title, prompt, initial, func(value string, err error) {
		done(strings.TrimSpace(value), err)
	})
}

func (u *terminalUI) inputRaw(title, prompt, initial string, done func(string, error)) {
	u.inputDialog(title, tuiNote{prompt, uiPlain}, initial, nil, done)
}

type plainPathField struct{ *tview.InputField }
type plainFieldScreen struct{ tcell.Screen }

func (f plainPathField) Draw(screen tcell.Screen) {
	// NO_COLOR 下将文本选区的固定配色改为终端反显。
	f.InputField.Draw(plainFieldScreen{screen})
}

func (s plainFieldScreen) SetContent(x, y int, mainc rune, combc []rune, style tcell.Style) {
	fg, bg, _ := style.Decompose()
	// tview 用这对颜色标记选区；去色时改为终端默认前景/背景反显。
	if fg == tview.Styles.PrimitiveBackgroundColor && bg == tview.Styles.PrimaryTextColor {
		style = style.Reverse(true)
	}
	s.Screen.SetContent(x, y, mainc, combc, style.Foreground(tcell.ColorDefault).Background(tcell.ColorDefault))
}

func (u *terminalUI) inputDialog(title string, prompt tuiNote, initial string, completer *pathCompleter, done func(string, error)) {
	f := u.textField("> ", initial)
	var field tview.Primitive = f
	if completer != nil && u.theme.plain {
		field = plainPathField{f}
	}
	copyView := tuiText()
	hint := u.footer(strings.TrimSpace(u.backend.lang.Text(" Enter Continue    Esc Cancel")))
	layout := tuiDialogLayout().AddItem(copyView, 1, 0, false).
		AddItem(field, 1, 0, true)
	height := 8
	var resizeCompletion func(int)
	var completionKey func(*tcell.EventKey) bool
	if completer != nil {
		candidates := tuiText().SetScrollable(true)
		layout.AddItem(candidates, 0, 1, false)
		height = 13
		resizeCompletion, completionKey = u.pathInputCompletion(f, candidates, hint, layout, completer)
	} else {
		layout.AddItem(nil, 0, 1, false)
	}
	layout.AddItem(hint, 1, 0, false)
	u.dialog(title, layout, height, func(w int) {
		lines := tuiWrap(display(prompt.text), w)
		copyView.SetText(u.theme.paint(strings.Join(lines, "\n"), prompt.role))
		layout.ResizeItem(copyView, len(lines), 0)
		if resizeCompletion != nil {
			resizeCompletion(w)
		}
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if completionKey != nil && completionKey(event) {
			return nil
		}
		switch event.Key() {
		case tcell.KeyEscape:
			u.closeDialog()
			done("", errCancelled)
			return nil
		case tcell.KeyEnter:
			u.closeDialog()
			done(f.GetText(), nil)
			return nil
		}
		return event
	})
}

// 只用内部按键事件唤醒 tview；工作协程不读写任何控件，也不等待重绘。
const pathCompletionReadyKey tcell.Key = 0x7fff

func (u *terminalUI) pathInputCompletion(f *tview.InputField, candidates, footer *tview.TextView, layout *tview.Flex, completer *pathCompleter) (func(int), func(*tcell.EventKey) bool) {
	l := u.backend.lang
	primary := strings.TrimSpace(l.Text(" Enter Continue    Esc Cancel"))
	tab := tuiCopy(l, "Tab Complete path", "Tab 补全路径")
	var names []string
	var note tuiNote
	var request pathRequest
	width := 0
	refresh := func() {
		var lines []string
		if note.text != "" {
			for _, line := range tuiWrap(note.text, width) {
				lines = append(lines, u.theme.paint(line, note.role))
			}
		}
		for _, name := range names {
			for _, line := range pathCandidateLines(name, width) {
				lines = append(lines, u.theme.paint(line, uiPlain))
			}
		}
		row, _ := candidates.GetScrollOffset()
		candidates.SetText(strings.Join(lines, "\n")).ScrollTo(row, 0)
		hint := tab
		if len(names) > 0 {
			hint += tuiCopy(l, " · PgUp/PgDn Scroll matches", " · PgUp/PgDn 翻看匹配项")
		}
		lines = append(tuiWrap(primary, width), tuiWrap(hint, width)...)
		footer.SetText(u.theme.paint(strings.Join(lines, "\n"), uiPlain))
		layout.ResizeItem(footer, len(lines), 0)
	}
	setFeedback := func(next tuiNote, matches []string) {
		note, names = next, matches
		candidates.ScrollToBeginning()
		if width > 0 {
			refresh()
		}
	}
	f.SetAcceptanceFunc(func(value string, _ rune) bool {
		if !safePathText(value) {
			setFeedback(unsafePathNote(l), nil)
			return false
		}
		return true
	})
	f.SetChangedFunc(func(string) {
		request.discard()
		if note.text != "" {
			setFeedback(tuiNote{}, nil)
		}
	})
	apply := func() {
		if result, ok := request.take(); ok {
			value := f.GetText()
			if result.value != value {
				f.SetText(result.value)
			}
			setFeedback(result.feedback(l, value), result.candidates)
		}
	}
	return func(w int) {
			if width != w {
				width = w
				refresh()
			}
			// 终端过小时，通用输入捕获可能跳过唤醒事件；恢复显示后再取结果。
			apply()
		}, func(event *tcell.EventKey) bool {
			switch event.Key() {
			case tcell.KeyEscape, tcell.KeyEnter:
				request.discard()
			case pathCompletionReadyKey:
				apply()
				return true
			case tcell.KeyTab:
				if request.result != nil {
					return true
				}
				screen := u.activeScreen
				request = completer.start(context.Background(), f.GetText(), func() {
					// 队列满时，已有的事件也会重绘并检查结果。
					_ = screen.PostEvent(tcell.NewEventKey(pathCompletionReadyKey, 0, tcell.ModNone))
				})
				if request.result != nil {
					setFeedback(tuiNote{tuiCopy(l, "Looking for local paths…", "正在查找本地路径…"), uiPlain}, nil)
				} else {
					setFeedback(pathLookupBusy(l), nil)
				}
				return true
			case tcell.KeyPgUp, tcell.KeyPgDn:
				if len(names) > 0 {
					candidates.InputHandler()(event, func(tview.Primitive) {})
					return true
				}
			case tcell.KeyRune:
				if !safePathText(string(event.Rune())) {
					setFeedback(unsafePathNote(l), nil)
					return true
				}
			}
			return false
		}
}
