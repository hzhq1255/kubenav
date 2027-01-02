package selector

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

type NamespaceSource interface {
	LocalCandidates(string) (activation.NamespaceCandidates, error)
	CandidatesContext(context.Context, string, time.Duration, *activation.NamespaceTarget) (activation.NamespaceCandidates, error)
}

// chooseNamespace 始终返回本地候选的目标快照，在线刷新只更新可选名称。
func chooseNamespace(screen tcell.Screen, lang i18n.Language, source NamespaceSource, env string) (string, activation.NamespaceTarget, error) {
	local, err := source.LocalCandidates(env)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	name, err := chooseNamespaceOnScreen(screen, lang, local, func(ctx context.Context) (activation.NamespaceCandidates, error) {
		return source.CandidatesContext(ctx, env, interaction.DefaultProbeTimeout, &local.Target)
	})
	return name, local.Target, err
}

func namespaceHint(lang i18n.Language, candidates activation.NamespaceCandidates) string {
	if !candidates.Online && candidates.Reason != "" {
		return fmt.Sprintf(lang.Text("Server namespaces unavailable (%s); showing local candidates."), lang.Text(candidates.Reason))
	}
	if candidates.Online {
		return lang.Text("Candidates from the API Server.")
	}
	return lang.Text("Local candidates.")
}

// screen 为 nil 时，和环境选择器一样使用控制终端，不在 stdout 写交互内容。
func chooseNamespaceOnScreen(screen tcell.Screen, lang i18n.Language, local activation.NamespaceCandidates, refresh func(context.Context) (activation.NamespaceCandidates, error)) (string, error) {
	picker := tview.NewApplication().EnablePaste(true)
	if screen != nil {
		picker.SetScreen(screen)
	}
	search := tview.NewInputField().SetFieldStyle(tcell.StyleDefault)
	search.SetBackgroundColor(tcell.ColorDefault)
	view := &namespacePicker{
		Box: tview.NewBox(), search: search, lang: lang,
		names: local.Names, active: local.Current, contextName: local.Context, session: local.Session,
	}
	if view.active == "" {
		view.active = "default"
	}
	search.SetChangedFunc(view.filter)
	view.filter("")
	view.current = max(0, slices.Index(view.visible, view.active))

	ctx, cancel := context.WithCancel(context.Background())
	var refreshClaimed atomic.Bool
	defer func() {
		// 终端异常退出时也不再接收尚未交付的刷新结果。
		refreshClaimed.Store(true)
		cancel()
	}()
	refreshFinished, closing := refresh == nil, false
	stop := func() {
		closing = true
		// QueueUpdateDraw 会等待事件循环。若后台已着手排入更新，
		// 由该更新负责退出；否则直接退出，不必等待网络请求。
		stopNow := refreshFinished || refreshClaimed.CompareAndSwap(false, true)
		cancel()
		if stopNow {
			picker.Stop()
		}
	}
	var selected string
	started := false
	if refresh != nil {
		view.hint = lang.Text("Loading namespaces from the server…")
	}
	picker.SetRoot(view, true).SetFocus(search).SetAfterDrawFunc(func(tcell.Screen) {
		if started {
			return
		}
		started = true
		if refresh == nil {
			return
		}
		go func() {
			candidates, err := refresh(ctx)
			if !refreshClaimed.CompareAndSwap(false, true) {
				return
			}
			picker.QueueUpdateDraw(func() {
				refreshFinished = true
				if closing {
					picker.Stop()
					return
				}
				if err != nil {
					view.hint = lang.Text("Server namespaces unavailable; showing local candidates.")
					view.warning = true
					return
				}
				view.hint = namespaceHint(lang, candidates)
				view.warning = !candidates.Online
				if candidates.Online {
					view.replaceNames(candidates.Names)
				}
			})
		}()
	}).SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if closing {
			return nil
		}
		if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC {
			stop()
			return nil
		}
		if !view.frameReady() {
			return nil
		}
		if event.Key() == tcell.KeyRune && event.Rune() == '?' {
			view.help = !view.help
			return nil
		}
		if view.help {
			return nil
		}
		if event.Key() == tcell.KeyRune && event.Rune() == '/' && view.search.GetText() == "" {
			return nil
		}
		switch event.Key() {
		case tcell.KeyCtrlU:
			view.search.SetText("")
		case tcell.KeyUp:
			view.move(-1)
		case tcell.KeyDown:
			view.move(1)
		case tcell.KeyPgUp:
			view.move(-view.pageSize)
		case tcell.KeyPgDn:
			view.move(view.pageSize)
		case tcell.KeyEnter:
			if len(view.visible) > 0 && view.shown != "" && view.shown == view.visible[view.current] && canConfirmFrame(view.screen, view.Box) {
				selected = view.visible[view.current]
				stop()
			}
		default:
			return event
		}
		return nil
	})
	if err := picker.Run(); err != nil {
		if !started {
			return "", ErrUnavailable
		}
		return "", errs.Wrap(err, "terminal selection failed")
	}
	if selected == "" {
		return "", interaction.ErrCancelled
	}
	return selected, nil
}

type namespacePicker struct {
	*tview.Box
	screen                   tcell.Screen
	shown                    string
	help                     bool
	search                   *tview.InputField
	lang                     i18n.Language
	names, visible           []string
	active, hint             string
	contextName              string
	session                  bool
	warning                  bool
	current, first, pageSize int
}

// 缩放事件可能晚于按键。只有屏幕与上一帧相同，才允许操作该帧的候选。
func (v *namespacePicker) frameReady() bool {
	if v.screen == nil {
		return false
	}
	_, _, w, h := v.GetRect()
	sw, sh := v.screen.Size()
	return selectorRoom(w, h) && w == sw && h == sh
}

func (v *namespacePicker) HasFocus() bool { return v.search.HasFocus() }

func (v *namespacePicker) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return v.search.InputHandler()
}

func (v *namespacePicker) PasteHandler() func(string, func(tview.Primitive)) {
	return func(text string, focus func(tview.Primitive)) {
		if !v.help && v.frameReady() {
			v.search.PasteHandler()(text, focus)
		}
	}
}

func (v *namespacePicker) filter(query string) {
	v.filterNames(query)
	v.current, v.first = 0, 0
}

func (v *namespacePicker) filterNames(query string) {
	query = strings.TrimSpace(query)
	v.visible = v.visible[:0]
	for _, name := range v.names {
		if environment.PickerSearch.MatchText(name, query) {
			v.visible = append(v.visible, name)
		}
	}
}

func (v *namespacePicker) replaceNames(names []string) {
	selected := ""
	if len(v.visible) > 0 {
		selected = v.visible[v.current]
	}
	v.names = names
	v.filterNames(v.search.GetText())
	if index := slices.Index(v.visible, selected); index >= 0 {
		v.current = index
	} else {
		v.move(0)
	}
}

func (v *namespacePicker) move(delta int) {
	v.current = min(max(0, v.current+delta), max(0, len(v.visible)-1))
}

func (v *namespacePicker) Draw(screen tcell.Screen) {
	v.screen, v.shown = screen, ""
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
		line(tview.Escape(tr("Enlarge the terminal to select.")))
		line(tview.Escape(tr("Esc Cancel")))
		return
	}
	frame := presentation.FrameWidth(width)
	x += (width - frame) / 2
	width = frame
	line(pickerTitle(tr("Choose a namespace"), width))
	if v.help {
		screen.HideCursor()
		line(selectorStyle(presentation.Heading) + tview.Escape(tr("Keyboard shortcuts")))
		for _, key := range []string{"? Back", "↑↓ Move", "PgUp/PgDn Page", "Ctrl-U Clear", "Enter Select", "Esc Cancel", "Ctrl-C Cancel"} {
			line(pickerKeys(tr(key)))
		}
		return
	}
	full := height >= 16
	if full {
		line(presentation.Rule(width, func(color, part string) string { return tint(color) + part }))
	}
	if v.contextName != "" {
		scope := tr("Shared entry")
		if v.session {
			scope = tr("Session copy")
		}
		prefix := fmt.Sprintf("%s  %d/%d  ", scope, len(v.visible), len(v.names))
		line(tint(presentation.Accent) + tview.Escape(prefix+render.Clip(presentation.Display(v.contextName), width-render.Width(prefix), true, "…")))
	}
	line(pickerInfo(tr("* = current namespace"), width))
	if full {
		top, base := presentation.SearchEdges(width)
		line(tint(presentation.RuleColor) + top)
		printSelectorCell(screen, "│", tint(presentation.RuleColor), x, y, 1)
		printSelectorCell(screen, "│", tint(presentation.RuleColor), x+width-1, y, 1)
		label := tr("Search: ")
		printSelectorCell(screen, label, tint(presentation.Accent), x+2, y, width-4)
		start := 2 + render.Width(label)
		v.search.SetRect(x+start, y, width-start-2, 1)
		v.search.Draw(screen)
		y++
		line(tint(presentation.RuleColor) + base)
	}
	bottom--
	var summary []string
	if len(v.visible) > 0 {
		name := presentation.Display(v.visible[v.current])
		if render.Width(name) > width-selectorNameX {
			summary = presentation.Wrap(name, width-2)
		}
	}
	if full {
		bottom = min(bottom, y+max(6, len(v.visible)+len(summary)+4))
	}
	footer := tr("Esc Cancel") + "  " + tr("? Help")
	if len(v.visible) > 0 {
		footer = tr("Enter Select") + "  " + footer
		if render.Width(footer+"  "+tr("↑↓ Move")) <= width {
			footer += "  " + tr("↑↓ Move")
		}
	}
	keys := pickerKeys(footer)
	if render.Width(footer+"  "+tr("Type to filter")) <= width {
		keys += "  " + tview.Escape(tr("Type to filter"))
	}
	printSelectorLine(screen, keys, x, bottom, width)
	bottom -= len(summary)
	var query []string
	if v.search.GetText() == "" {
		screen.HideCursor()
	} else {
		if !full {
			drawQuery(screen, v.search, tr("Search: "), x, y, width)
			y++
		}
		query = []string{strings.TrimSpace(v.search.GetText())}
	}
	if v.hint != "" {
		role := presentation.Plain
		if v.warning {
			role = presentation.Warning
		}
		text := v.hint
		for bottom-y >= 2 && text != "" {
			var chunk string
			chunk, text = render.Split(text, width)
			line(selectorStyle(role) + tview.Escape(chunk))
		}
	}
	if len(v.visible) == 0 {
		line(tview.Escape(tr("No matching namespaces")))
		return
	}

	if bottom <= y {
		return
	}
	v.pageSize = max(1, bottom-y-1)
	v.first = max(v.current-v.pageSize+1, min(v.current, v.first))
	v.first = min(v.first, max(0, len(v.visible)-v.pageSize))
	end := min(len(v.visible), v.first+v.pageSize)
	for row := v.first; row < end && y < bottom; row, y = row+1, y+1 {
		if row == v.current {
			focusBand(screen, x, y, width)
		}
		if row == v.first && v.first > 0 {
			printSelectorCell(screen, "↑", "[::d]", x, y, 1)
		} else if row == end-1 && end < len(v.visible) {
			printSelectorCell(screen, "↓", "[::d]", x, y, 1)
		}
		nameStyle, markStyle := "", ""
		name := v.visible[row]
		if row == v.current {
			nameStyle, markStyle = selectorStyle(presentation.Focus), tint(presentation.RowText)+selectorStyle(presentation.Heading)
			v.shown = name
			for i, part := range summary {
				if i == 0 {
					printSelectorCell(screen, "◇", tint(presentation.Accent), x, bottom, 1)
				}
				printSelectorCell(screen, part, selectorStyle(presentation.Heading), x+2, bottom+i, width-2)
			}
		}
		if width > selectorMarkerX {
			printSelectorCell(screen, interaction.CurrentMark(name, v.active), markStyle, x+selectorMarkerX, y, 1)
		}
		pickerValue(screen, presentation.Display(name), name, nameStyle, query, false, x+selectorNameX, y, width-selectorNameX)
	}
}
