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
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

type NamespaceSource interface {
	LocalCandidates(string) (activation.NamespaceCandidates, error)
	CandidatesContext(context.Context, string, time.Duration, *activation.NamespaceTarget) (activation.NamespaceCandidates, error)
}

// chooseNamespace 始终返回本地候选的目标快照，在线刷新只更新可选名称。
func chooseNamespace(screen tcell.Screen, lang locale.Language, source NamespaceSource, env string) (string, activation.NamespaceTarget, error) {
	local, err := source.LocalCandidates(env)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	current := local.Current
	if current == "" {
		current = "default"
	}
	name, err := chooseNamespaceOnScreen(screen, lang, local.Names, current, func(ctx context.Context) (activation.NamespaceCandidates, error) {
		return source.CandidatesContext(ctx, env, interaction.DefaultProbeTimeout, &local.Target)
	})
	return name, local.Target, err
}

func namespaceHint(lang locale.Language, candidates activation.NamespaceCandidates) string {
	if !candidates.Online && candidates.Reason != "" {
		return fmt.Sprintf(lang.Text("Server namespaces unavailable (%s); showing local candidates."), lang.Text(candidates.Reason))
	}
	if candidates.Online {
		return lang.Text("Candidates from the API Server.")
	}
	return lang.Text("Local candidates.")
}

// screen 为 nil 时，和环境选择器一样使用控制终端，不在 stdout 写交互内容。
func chooseNamespaceOnScreen(screen tcell.Screen, lang locale.Language, names []string, active string, refresh func(context.Context) (activation.NamespaceCandidates, error)) (string, error) {
	picker := tview.NewApplication().EnablePaste(true)
	if screen != nil {
		picker.SetScreen(screen)
	}
	search := tview.NewInputField().SetFieldStyle(tcell.StyleDefault)
	search.SetBackgroundColor(tcell.ColorDefault)
	view := &namespacePicker{
		Box: tview.NewBox(), search: search, lang: lang,
		names: names, active: active,
	}
	search.SetChangedFunc(view.filter)
	view.filter("")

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
			_, _, width, height := view.GetRect()
			if len(view.visible) > 0 && selectorRoom(width, height) {
				selected = view.visible[view.current]
				stop()
			}
		case tcell.KeyEscape, tcell.KeyCtrlC:
			stop()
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
	search                   *tview.InputField
	lang                     locale.Language
	names, visible           []string
	active, hint             string
	warning                  bool
	current, first, pageSize int
}

func (v *namespacePicker) HasFocus() bool { return v.search.HasFocus() }

func (v *namespacePicker) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return v.search.InputHandler()
}

func (v *namespacePicker) PasteHandler() func(string, func(tview.Primitive)) {
	return v.search.PasteHandler()
}

func (v *namespacePicker) filter(query string) {
	v.filterNames(query)
	v.current, v.first = 0, 0
}

func (v *namespacePicker) filterNames(query string) {
	query = strings.ToLower(strings.TrimSpace(query))
	v.visible = v.visible[:0]
	for _, name := range v.names {
		if strings.Contains(strings.ToLower(name), query) {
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
	line(selectorStyle(presentation.Heading) + tview.Escape(tr("Choose a namespace")))
	line(tview.Escape(tr("* = current namespace")))
	bottom--
	footer := tr("↑↓  Type to filter  Enter Select  Esc Cancel")
	if render.Width(footer) > width {
		footer = tr("↑↓  Enter Select  Esc Cancel  ? Help")
		footer = strings.Split(footer, "  ?")[0]
	}
	if len(v.visible) == 0 {
		footer = tr("Type to filter  Esc Cancel")
	}
	printSelectorLine(screen, tview.Escape(footer), x, bottom, width)
	if v.search.GetText() == "" {
		screen.HideCursor()
	} else {
		_, labelWidth := tview.Print(screen, tr("Search: "), x, y, width, tview.AlignLeft, tcell.ColorDefault)
		fieldWidth := width - labelWidth
		if fieldWidth > 0 {
			v.search.SetRect(x+labelWidth, y, fieldWidth, 1)
			v.search.Draw(screen)
		}
		y++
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

	v.pageSize = max(1, bottom-y-selectorBottomPadding)
	v.first = max(v.current-v.pageSize+1, min(v.current, v.first))
	v.first = min(v.first, max(0, len(v.visible)-v.pageSize))
	end := min(len(v.visible), v.first+v.pageSize)
	for row := v.first; row < end && y < bottom; row, y = row+1, y+1 {
		if row == v.first && v.first > 0 {
			printSelectorCell(screen, "↑", "[::d]", x, y, 1)
		} else if row == end-1 && end < len(v.visible) {
			printSelectorCell(screen, "↓", "[::d]", x, y, 1)
		}
		nameStyle, markStyle := "", ""
		if row == v.current {
			if width > 2 {
				printSelectorCell(screen, ">", selectorStyle(presentation.Focus), x+2, y, 1)
			}
			nameStyle, markStyle = selectorStyle(presentation.Focus), selectorStyle(presentation.Heading)
		}
		name := v.visible[row]
		if width > selectorMarkerX {
			printSelectorCell(screen, interaction.CurrentMark(name, v.active), markStyle, x+selectorMarkerX, y, 1)
		}
		printSelectorCell(screen, presentation.Display(name), nameStyle, x+selectorNameX, y, width-selectorNameX)
	}
}
