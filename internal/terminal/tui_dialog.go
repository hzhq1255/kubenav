package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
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
	return tuiText().SetText(u.theme.paint(text, presentation.Plain))
}

func (u *terminalUI) message(title string, doc tuiDocument) {
	body, resize := u.document(doc)
	text := presentation.Bilingual(u.backend.lang, "Enter / Esc Close  ·  ↑↓ / PgUp PgDn Scroll", "Enter / Esc 关闭  ·  ↑↓ / PgUp PgDn 翻页")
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

func (u *terminalUI) inputDialog(title string, prompt presentation.Note, initial string, completer *presentation.PathCompleter, done func(string, error)) {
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

func (u *terminalUI) pathInputCompletion(f *tview.InputField, candidates, footer *tview.TextView, layout *tview.Flex, completer *presentation.PathCompleter) (func(int), func(*tcell.EventKey) bool) {
	l := u.backend.lang
	primary := strings.TrimSpace(l.Text(" Enter Continue    Esc Cancel"))
	tab := presentation.Bilingual(l, "Tab Complete path", "Tab 补全路径")
	var names []string
	var note presentation.Note
	var request presentation.PathRequest
	width := 0
	refresh := func() {
		var lines []string
		if note.Text != "" {
			for _, line := range presentation.Wrap(note.Text, width) {
				lines = append(lines, u.theme.paint(line, note.Role))
			}
		}
		for _, name := range names {
			for _, line := range presentation.PathCandidateLines(name, width) {
				lines = append(lines, u.theme.paint(line, presentation.Plain))
			}
		}
		row, _ := candidates.GetScrollOffset()
		candidates.SetText(strings.Join(lines, "\n")).ScrollTo(row, 0)
		hint := tab
		if len(names) > 0 {
			hint += presentation.Bilingual(l, " · PgUp/PgDn Scroll matches", " · PgUp/PgDn 翻看匹配项")
		}
		lines = append(presentation.Wrap(primary, width), presentation.Wrap(hint, width)...)
		footer.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Plain))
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
		if !presentation.SafePathText(value) {
			setFeedback(presentation.UnsafePathNote(l), nil)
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
					setFeedback(presentation.Note{Text: presentation.Bilingual(l, "Looking for local paths…", "正在查找本地路径…"), Role: presentation.Plain}, nil)
				} else {
					setFeedback(presentation.PathLookupBusy(l), nil)
				}
				return true
			case tcell.KeyPgUp, tcell.KeyPgDn:
				if len(names) > 0 {
					candidates.InputHandler()(event, func(tview.Primitive) {})
					return true
				}
			case tcell.KeyRune:
				if !presentation.SafePathText(string(event.Rune())) {
					setFeedback(presentation.UnsafePathNote(l), nil)
					return true
				}
			}
			return false
		}
}

// 菜单和多选共用光标列；默认标记、勾选和选择文字由各视图提供。
func (u *terminalUI) menu(count, selected int, line func(i, width int) string) (*tview.Table, func(int), func()) {
	table := tuiTable()
	width, previous := 0, -1
	update := func() {
		i, _ := table.GetSelection()
		if previous >= 0 && previous < count {
			table.GetCell(previous, 0).SetText(u.theme.cursor(false) + line(previous, width-2))
		}
		if i >= 0 && i < count {
			table.GetCell(i, 0).SetText(u.theme.cursor(true) + line(i, width-2))
		}
		previous = i
	}
	table.Select(selected, 0)
	table.SetSelectionChangedFunc(func(_, _ int) { update() })
	resize := func(w int) {
		if w == width {
			return
		}
		width = w
		for i := 0; i < count; i++ {
			table.SetCell(i, 0, tuiCell(u.theme.cursor(false)+line(i, width-2)))
		}
		update()
	}
	refresh := func() {
		w := width
		width = -1
		resize(w)
	}
	return table, resize, refresh
}

func (u *terminalUI) confirmDialog(title string, doc tuiDocument, question, action, risk string, done func(bool, error)) {
	l := u.backend.lang
	body, resizeBody := u.document(doc)
	options := []string{l.Text("Cancel"), l.Text(action)}
	choices, resizeChoices, _ := u.menu(len(options), 0, func(i, width int) string {
		return u.theme.paint(render.Clip(options[i], width, false, "…"), presentation.Plain)
	})
	finish := func(accepted bool) {
		u.closeDialog()
		if accepted && u.busy {
			u.setBusy(presentation.Bilingual(l, "Writing changes…", "正在写入变更…"))
		}
		done(accepted, nil)
	}
	choices.SetSelectedFunc(func(row, _ int) { finish(row == 1) })
	riskView, questionView := tuiText(), tuiText()
	hint := u.footer(presentation.Bilingual(l, "Enter Select · Esc Cancel  [y/N]\n↑↓ Choose · PgUp/PgDn Review", "Enter 选择 · Esc 取消  [y/N]\n↑↓ 移动 · PgUp/PgDn 翻页"))
	layout := tuiDialogLayout().AddItem(riskView, 0, 0, false).AddItem(body, 0, 1, false).
		AddItem(questionView, 1, 0, false).AddItem(choices, 2, 0, true).AddItem(hint, 2, 0, false)
	u.dialog(title, layout, 20, func(w int) {
		resizeBody(w)
		resizeChoices(w)
		lines := presentation.Wrap(l.Text(question), w)
		questionView.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Heading))
		layout.ResizeItem(questionView, len(lines), 0)
		if risk != "" {
			lines := presentation.Wrap(risk, w)
			riskView.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Warning))
			layout.ResizeItem(riskView, len(lines), 0)
		}
	}, func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			finish(false)
			return nil
		case tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyHome, tcell.KeyEnd:
			body.InputHandler()(event, func(tview.Primitive) {})
			return nil
		case tcell.KeyRune:
			switch event.Rune() {
			case 'y':
				finish(true)
				return nil
			case 'n':
				finish(false)
				return nil
			}
		}
		return event
	})
}

func (u *terminalUI) pickDialog(title string, labels []string, selected int, done func(int, error)) {
	choices, resize, _ := u.menu(len(labels), selected, func(i, width int) string {
		return u.theme.paint(render.Clip(presentation.Display(labels[i]), width, false, "…"), presentation.Plain)
	})
	choices.SetSelectedFunc(func(row, _ int) {
		u.closeDialog()
		done(row, nil)
	})
	hint := presentation.Bilingual(u.backend.lang, "Enter Continue  ·  Esc Cancel  ·  ↑↓ Choose", "Enter 继续  ·  Esc 取消  ·  ↑↓ 选择")
	footer := u.footer(hint)
	layout := tuiDialogLayout().AddItem(choices, 0, 1, true).AddItem(footer, 1, 0, false)
	u.dialog(title, layout, min(20, len(labels)+4), func(w int) {
		resize(w)
		lines := presentation.Wrap(hint, w)
		footer.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Plain))
		layout.ResizeItem(footer, len(lines), 0)
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			u.closeDialog()
			done(0, interaction.ErrCancelled)
			return nil
		}
		return event
	})
}

func (u *terminalUI) contextDialog(source string, options []importing.SourceContext, done func([]string, error)) {
	l := u.backend.lang
	checked := make([]bool, len(options))
	selected := 0
	for i, option := range options {
		checked[i] = option.Current
		if option.Current {
			selected = i
		}
	}
	table, resizeMenu, refresh := u.menu(len(options), selected, func(i, width int) string {
		option := options[i]
		check, current := "[ ]", " "
		if checked[i] {
			check = "[x]"
		}
		if option.Current {
			current = "*"
		}
		name := render.Clip(presentation.Display(option.Name), min(max(width/2, 20), width-6), false, "…")
		line := check + " " + current + " " + name
		detail, role := option.Details.Server, presentation.Plain
		if option.Problem != nil {
			detail, role = l.Localize(option.Problem).Error(), presentation.Warning
		}
		if w := width - render.Width(line) - 2; w >= 12 && detail != "" {
			return u.theme.paint(line+"  ", presentation.Plain) + u.theme.paint(render.Clip(presentation.Display(detail), w, role == presentation.Plain, "…"), role)
		}
		return u.theme.paint(line, presentation.Plain)
	})
	label, legend := tuiText(), u.footer(l.Text("* = source current context"))
	hint := presentation.Bilingual(l, "Enter Continue  ·  Esc Cancel\n↑↓ Move  ·  Space Toggle  ·  a All", "Enter 继续  ·  Esc 取消\n↑↓ 移动  ·  空格勾选  ·  a 全选")
	footer := u.footer(hint)
	layout := tuiDialogLayout().AddItem(label, 1, 0, false).AddItem(legend, 1, 0, false).
		AddItem(table, 0, 1, true).AddItem(footer, 2, 0, false)
	u.dialog("Select contexts", layout, 18, func(w int) {
		resizeMenu(w)
		prefix := u.label("Source")
		label.SetText(u.theme.paint(prefix+render.Clip(presentation.Display(source), w-render.Width(prefix), true, "…"), presentation.Plain))
	}, func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			u.closeDialog()
			done(nil, interaction.ErrCancelled)
			return nil
		case tcell.KeyEnter:
			var names []string
			for i, check := range checked {
				if check {
					names = append(names, options[i].Name)
				}
			}
			if len(names) == 0 {
				footer.SetText(u.theme.paint(presentation.Bilingual(l, "Select at least one context.\nSpace Toggle  ·  Esc Cancel", "请至少勾选一个上下文。\n空格勾选  ·  Esc 取消"), presentation.Warning))
			} else {
				u.closeDialog()
				done(names, nil)
			}
			return nil
		case tcell.KeyRune:
			i, _ := table.GetSelection()
			switch event.Rune() {
			case ' ':
				if i >= 0 && i < len(checked) {
					checked[i] = !checked[i]
					refresh()
				}
			case 'a':
				for i := range checked {
					checked[i] = true
				}
				refresh()
			default:
				return event
			}
			footer.SetText(u.theme.paint(hint, presentation.Plain))
			return nil
		}
		return event
	})
}

func (u *terminalUI) metadataDialog(context string, original model.Metadata, values interaction.Suggestions, done func(model.Metadata, error)) {
	l := u.backend.lang
	names := []string{"Name", "Group", "Tags (comma-separated)", "Description"}
	var fields []*tview.InputField
	for _, value := range []string{original.Name, original.Group, strings.Join(original.Tags, ", "), original.Description} {
		fields = append(fields, u.textField("", value))
	}
	addSuggestions(fields[1], values.Groups, false)
	addSuggestions(fields[2], values.Tags, true)
	hint := presentation.Bilingual(l, "Tab Next · Enter Continue · Esc Cancel", "Tab 下项 · Enter 继续 · Esc 取消")
	target, footer := tuiText(), u.footer(hint)
	layout := tuiDialogLayout().AddItem(target, 1, 0, false)
	for i, f := range fields {
		layout.AddItem(f, 1, 0, i == 0)
	}
	buttons := tuiText()
	layout.AddItem(buttons, 2, 0, false).AddItem(nil, 0, 1, false).AddItem(footer, 1, 0, false)
	current := 0
	move := func(i int) {
		current = (i + 6) % 6
		for j, f := range fields {
			label := "  "
			if j == current {
				label = "> "
			}
			f.SetLabel(tview.Escape(label + u.label(names[j])))
		}
		buttons.SetText(u.theme.cursor(current == 4) + u.theme.paint(l.Text("Continue"), presentation.Plain) + "\n" +
			u.theme.cursor(current == 5) + u.theme.paint(l.Text("Cancel"), presentation.Plain))
		if current < len(fields) {
			u.screen.SetFocus(fields[current])
		} else {
			u.screen.SetFocus(buttons)
		}
	}
	cancel := func() {
		u.closeDialog()
		done(original, interaction.ErrCancelled)
	}
	save := func() {
		meta := model.Metadata{
			Name: strings.TrimSpace(fields[0].GetText()), Group: strings.TrimSpace(fields[1].GetText()),
			Tags: interaction.ParseTags(fields[2].GetText()), Description: strings.TrimSpace(fields[3].GetText()),
		}
		if err := meta.Validate(); err != nil {
			footer.SetText(u.theme.paint(l.Text("A name is required."), presentation.Failure))
			move(0)
			return
		}
		u.closeDialog()
		done(meta, nil)
	}
	for i, f := range fields {
		f.SetDoneFunc(func(key tcell.Key) {
			switch key {
			case tcell.KeyEscape:
				cancel()
			case tcell.KeyTab, tcell.KeyEnter:
				move(i + 1)
			case tcell.KeyBacktab:
				move(i - 1)
			}
		})
	}
	u.dialog("Management info", layout, 12, func(w int) {
		prefix := u.label("Context")
		target.SetText(u.theme.paint(prefix+render.Clip(presentation.Display(context), w-render.Width(prefix), false, "…"), presentation.Plain))
	}, func(event *tcell.EventKey) *tcell.EventKey {
		if current < len(fields) {
			return event
		}
		switch event.Key() {
		case tcell.KeyEscape:
			cancel()
		case tcell.KeyTab:
			move(current + 1)
		case tcell.KeyBacktab:
			move(current - 1)
		case tcell.KeyEnter:
			if current == 4 {
				save()
			} else {
				cancel()
			}
		default:
			return event
		}
		return nil
	})
	move(0)
}

func addSuggestions(f *tview.InputField, values []string, tags bool) {
	if len(values) == 0 {
		return
	}
	f.SetAutocompleteFunc(func(text string) []string {
		prefix, suffix := "", text
		if i := strings.LastIndex(text, ","); tags && i >= 0 {
			prefix, suffix = text[:i+1]+" ", strings.TrimLeft(text[i+1:], " ")
		}
		if suffix == "" {
			return nil
		}
		var options []string
		for _, value := range values {
			if presentation.Display(value) == value && !strings.EqualFold(value, suffix) && strings.HasPrefix(strings.ToLower(value), strings.ToLower(suffix)) {
				options = append(options, prefix+value)
			}
		}
		return options
	})
}

// 只有事件循环绘制弹窗；后台任务等待结果时不持有库锁。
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
		return interaction.ErrCancelled
	}
	return err
}

func (u *terminalUI) editMetadata(context string, metadata *model.Metadata, values interaction.Suggestions) error {
	edited, err := interact(u, func(done func(model.Metadata, error)) {
		// 读取已结束；等待用户编辑时保留任务互斥，只清除进度提示。
		u.setBusy("")
		u.metadataDialog(context, *metadata, values, done)
	})
	if err == nil {
		*metadata = edited
	}
	return err
}

type tuiOutcome struct {
	notice      presentation.Note
	doc         tuiDocument
	focus       []string
	reload      bool
	clearChecks bool
}

func (u *terminalUI) setBusy(text string) {
	u.busyNotice = presentation.Note{Text: text, Role: presentation.Plain}
	u.renderKeys()
}

func (u *terminalUI) showCancelled() {
	u.notice = presentation.Note{}
	u.cancelled = true
	u.renderKeys()
}

func (u *terminalUI) clearNotice() {
	u.notice = presentation.Note{}
	u.cancelled = false
}

func (u *terminalUI) runTask(title string, operation func() (tuiOutcome, error)) {
	u.busy = true
	u.clearNotice()
	u.setBusy(presentation.Bilingual(u.backend.lang, "Reading…", "正在读取…"))
	go func() {
		result, err := operation()
		u.screen.QueueUpdateDraw(func() {
			u.busy = false
			if u.terminalErr != nil {
				// 等读取任务释放连接后再退出，避免后台任务继续等待事件循环。
				u.screen.Stop()
				return
			}
			if errors.Is(err, interaction.ErrCancelled) || errors.Is(err, context.Canceled) {
				u.showCancelled()
				return
			}
			lang := u.backend.lang
			if err != nil {
				msg := lang.Localize(err).Error()
				result.doc = append(tuiDocument{{title: presentation.Bilingual(lang, "Could not complete "+strings.ToLower(title), "操作未完成："+lang.Text(title)),
					titleRole: presentation.Failure, notes: []presentation.Note{{Text: msg, Role: presentation.Failure}}}}, result.doc...)
			}
			if result.clearChecks {
				clear(u.checked)
			}
			if result.reload && u.reload(result.focus) != nil {
				if result.clearChecks {
					u.renderRows(nil)
				}
				// 目录刷新是独立的读取步骤，失败不能误报为操作失败或暴露下游路径。
				msg := presentation.Bilingual(lang, "Could not reload the library. The list may be out of date.", "无法重新读取配置库，列表可能已过时。")
				result.doc = append(tuiDocument{{notes: []presentation.Note{{Text: msg, Role: presentation.Failure}}}}, result.doc...)
			}
			u.notice = result.notice
			u.renderKeys()
			if len(result.doc) == 0 && render.Width(presentation.Display(result.notice.Text)) > u.width-2 {
				result.doc = tuiDocument{{notes: []presentation.Note{result.notice}}}
			}
			if len(result.doc) > 0 {
				u.message(title, result.doc)
			}
		})
	}()
}

func (u *terminalUI) writing() {
	u.screen.QueueUpdateDraw(func() {
		u.setBusy(presentation.Bilingual(u.backend.lang, "Writing changes…", "正在写入变更…"))
	})
}

// 用例决定取消是否早于提交，不覆盖已经完成的结果。
func (u *terminalUI) cancellable(message string, operation func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.screen.QueueUpdateDraw(func() {
		u.cancelBusy = cancel
		u.setBusy(message)
	})
	err := operation(ctx)
	u.screen.QueueUpdateDraw(func() {
		u.cancelBusy = nil
		u.setBusy(presentation.Bilingual(u.backend.lang, "Reading…", "正在读取…"))
	})
	return err
}
