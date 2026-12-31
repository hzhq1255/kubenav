package tui

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
	"github.com/rivo/tview"
)

func (u *terminalUI) textField(label, initial string) *tview.InputField {
	f := tview.NewInputField().SetFieldWidth(0).SetText(initial).SetLabel(tview.Escape(label)).
		SetPlaceholderStyle(tcell.StyleDefault).
		SetAutocompleteUseTags(false).
		SetAutocompleteStyles(tcell.ColorDefault, tcell.StyleDefault, tcell.StyleDefault.Bold(true))
	// 外层 Box 和内层 TextArea 各自绘制背景，标签继承内层背景。
	f.SetFormAttributes(0, u.theme.color(presentation.Focus), tcell.ColorDefault, tcell.ColorDefault, tcell.ColorDefault)
	f.SetBackgroundColor(tcell.ColorDefault)
	return f
}

func (u *terminalUI) input(title, prompt, initial string, done func(string, error)) {
	u.inputRaw(title, prompt, initial, func(value string, err error) {
		done(strings.TrimSpace(value), err)
	})
}

func (u *terminalUI) inputRaw(title, prompt, initial string, done func(string, error)) {
	u.inputDialog(title, presentation.Note{Text: prompt, Role: presentation.Plain}, initial, nil, done)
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

func (u *terminalUI) inputDialog(title string, prompt presentation.Note, initial string, completer *completion.PathCompleter, done func(string, error)) {
	f := u.textField("> ", initial)
	var field tview.Primitive = f
	if title == "Search names, groups and tags" {
		f.SetLabel("╭ > ")
		end := tuiText().SetText(u.theme.tone(presentation.Accent, "╮"))
		field = tview.NewFlex().AddItem(f, 0, 1, true).AddItem(end, 1, 0, false)
	}
	if completer != nil && u.theme.plain {
		field = plainPathField{f}
	}
	copyView := tuiText()
	hint := u.footer(strings.TrimSpace(u.backend.Lang.Text(" Enter Continue    Esc Cancel")))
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
		lines := presentation.Wrap(presentation.Display(prompt.Text), w)
		copyView.SetText(u.theme.paint(strings.Join(lines, "\n"), prompt.Role))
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
			done("", interaction.ErrCancelled)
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

func (u *terminalUI) pathInputCompletion(f *tview.InputField, candidates, footer *tview.TextView, layout *tview.Flex, completer *completion.PathCompleter) (func(int), func(*tcell.EventKey) bool) {
	l := u.backend.Lang
	primary := strings.TrimSpace(l.Text(" Enter Continue    Esc Cancel"))
	tab := l.Text("Tab Complete path")
	var names []string
	var note presentation.Note
	var request completion.PathRequest
	width := 0
	refresh := func() {
		var lines []string
		if note.Text != "" {
			for _, line := range presentation.Wrap(note.Text, width) {
				lines = append(lines, u.theme.paint(line, note.Role))
			}
		}
		for _, name := range names {
			for _, line := range completion.PathCandidateLines(name, width) {
				lines = append(lines, u.theme.paint(line, presentation.Plain))
			}
		}
		row, _ := candidates.GetScrollOffset()
		candidates.SetText(strings.Join(lines, "\n")).ScrollTo(row, 0)
		hint := tab
		if len(names) > 0 {
			hint += l.Text(" · PgUp/PgDn Scroll matches")
		}
		lines = append(presentation.Wrap(primary, width), presentation.Wrap(hint, width)...)
		footer.SetText(u.theme.footerKeys(strings.Join(lines, "\n")))
		layout.ResizeItem(footer, len(lines), 0)
	}
	setFeedback := func(next presentation.Note, matches []string) {
		note, names = next, matches
		candidates.ScrollToBeginning()
		if width > 0 {
			refresh()
		}
	}
	f.SetAcceptanceFunc(func(value string, _ rune) bool {
		if !completion.SafePathText(value) {
			setFeedback(completion.UnsafePathNote(l), nil)
			return false
		}
		return true
	})
	f.SetChangedFunc(func(string) {
		request.Discard()
		if note.Text != "" {
			setFeedback(presentation.Note{}, nil)
		}
	})
	apply := func() {
		if result, ok := request.Take(); ok {
			value := f.GetText()
			if result.Value != value {
				f.SetText(result.Value)
			}
			setFeedback(result.Feedback(l, value), result.Candidates)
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
				request.Discard()
			case pathCompletionReadyKey:
				apply()
				return true
			case tcell.KeyTab:
				if request.Active() {
					return true
				}
				screen := u.activeScreen
				request = completer.Start(context.Background(), f.GetText(), func() {
					// 队列满时，已有的事件也会重绘并检查结果。
					_ = screen.PostEvent(tcell.NewEventKey(pathCompletionReadyKey, 0, tcell.ModNone))
				})
				if request.Active() {
					setFeedback(presentation.Note{Text: l.Text("Looking for local paths…"), Role: presentation.Plain}, nil)
				} else {
					setFeedback(completion.PathLookupBusy(l), nil)
				}
				return true
			case tcell.KeyPgUp, tcell.KeyPgDn:
				if len(names) > 0 {
					candidates.InputHandler()(event, func(tview.Primitive) {})
					return true
				}
			case tcell.KeyRune:
				if !completion.SafePathText(string(event.Rune())) {
					setFeedback(completion.UnsafePathNote(l), nil)
					return true
				}
			}
			return false
		}
}
