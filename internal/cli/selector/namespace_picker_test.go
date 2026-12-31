package selector

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

type fakeNamespaces struct {
	localCandidates   func(string) (activation.NamespaceCandidates, error)
	candidatesContext func(context.Context, string, time.Duration) (activation.NamespaceCandidates, error)
}

func (f fakeNamespaces) LocalCandidates(env string) (activation.NamespaceCandidates, error) {
	return f.localCandidates(env)
}

func (f fakeNamespaces) CandidatesContext(ctx context.Context, env string, timeout time.Duration, expected *activation.NamespaceTarget) (activation.NamespaceCandidates, error) {
	if expected == nil {
		panic("在线刷新必须携带本地目标快照")
	}
	return f.candidatesContext(ctx, env, timeout)
}

func TestNamespaceLocalFailurePrecedesScreenAndRefresh(t *testing.T) {
	failure := errors.New("local candidates failed")
	source := fakeNamespaces{localCandidates: func(string) (activation.NamespaceCandidates, error) {
		return activation.NamespaceCandidates{}, failure
	}}
	name, target, err := chooseNamespace(failedPickerInitScreen{}, i18n.English, source, "")
	if err != failure || name != "" || target != (activation.NamespaceTarget{}) {
		t.Fatalf("name=%q target=%v err=%v", name, target, err)
	}
}

type namespaceFixture struct {
	lang       i18n.Language
	namespaces fakeNamespaces
}

func TestNamespacePickerSearchAndCancel(t *testing.T) {
	paste := append([]tcell.Event{tcell.NewEventPaste(true)}, typedRunes("ops")...)
	paste = append(paste, tcell.NewEventPaste(false))
	for _, tc := range []struct {
		name   string
		events []tcell.Event
		want   string
	}{
		{"filter and select", append(typedRunes("OPS"), pickerKey(tcell.KeyEnter)), "devops"},
		{"slash search", append(typedRunes("/OPS"), pickerKey(tcell.KeyEnter)), "devops"},
		{"initial focus", []tcell.Event{pickerKey(tcell.KeyEnter)}, "team"},
		{"paste filters", append(paste, pickerKey(tcell.KeyEnter)), "devops"},
		{"help ignores paste", append(append(typedRunes("?"), paste...), typedRunes("?")[0], pickerKey(tcell.KeyEnter)), "team"},
		{"move and select", []tcell.Event{pickerKey(tcell.KeyUp), pickerKey(tcell.KeyEnter)}, "devops"},
		{"help ignores enter", []tcell.Event{pickerKey(tcell.KeyDown), typedRunes("?")[0], pickerKey(tcell.KeyEnter), typedRunes("?")[0], pickerKey(tcell.KeyEnter)}, "team"},
		{"escape", []tcell.Event{pickerKey(tcell.KeyEscape)}, ""},
		{"ctrl-c", []tcell.Event{pickerKey(tcell.KeyCtrlC)}, ""},
		{"no match ignores enter", append(typedRunes("z"), pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEscape)), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), events: tc.events}
			var frame string
			screen.capture = func(contents string) {
				frame = contents
				// 粘贴结束前不会重绘，须一次投递完整事件组。
				if len(screen.events) > 0 {
					if _, ok := screen.events[0].(*tcell.EventPaste); ok {
						for _, event := range screen.events[:len(paste)] {
							if err := screen.PostEvent(event); err != nil {
								t.Error(err)
							}
						}
						screen.events = screen.events[len(paste):]
					}
				}
			}
			type result struct {
				name string
				err  error
			}
			done := make(chan result, 1)
			go func() {
				got, err := chooseNamespaceOnScreen(screen, i18n.English, activation.NamespaceCandidates{Names: []string{"devops", "team"}, Current: "team"}, nil)
				done <- result{got, err}
			}()
			select {
			case got := <-done:
				if tc.want == "" && !errors.Is(got.err, interaction.ErrCancelled) ||
					tc.want != "" && (got.err != nil || got.name != tc.want) {
					t.Errorf("命名空间选择得到 %q, %v，期望 %q", got.name, got.err, tc.want)
				}
				if tc.name == "no match ignores enter" && !strings.Contains(frame, "No matching namespaces") {
					t.Errorf("无结果画面不正确:\n%s", frame)
				}
			case <-time.After(3 * time.Second):
				_ = screen.PostEvent(pickerKey(tcell.KeyEscape))
				t.Fatal("命名空间选择器未响应")
			}
		})
	}
}

func TestNamespaceFullFocusAndResize(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(35, 11)
	v := &namespacePicker{Box: tview.NewBox(), screen: screen, search: tview.NewInputField(), names: []string{"devops", "team"}, current: 1}
	v.search.SetChangedFunc(v.filter)
	v.SetRect(0, 0, 35, 11)
	v.PasteHandler()("ops", nil)
	screen.SetSize(80, 24)
	v.SetRect(0, 0, 80, 24)
	if v.search.GetText() != "" || v.current != 1 {
		t.Error("小窗口粘贴改变了筛选或焦点")
	}
	base := "platform-" + strings.Repeat("x", 53)
	for _, w := range []int{36, 60, 80, 209} {
		s := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: w, height: 12, events: []tcell.Event{pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter)}}
		var frames []string
		s.capture = func(frame string) { frames = append(frames, strings.Join(strings.Fields(frame), "")) }
		name, err := chooseNamespaceOnScreen(s, i18n.English, activation.NamespaceCandidates{Names: []string{base + "a", base + "b"}, Context: "prod", Session: true}, nil)
		if !strings.Contains(frames[0], "Sessioncopy2/2prod") {
			t.Errorf("缺少会话作用域：%s", frames[0])
		}
		if err != nil || name != base+"b" || len(frames) < 2 || !strings.Contains(frames[0], base+"a") || !strings.Contains(frames[1], base+"b") {
			t.Errorf("%d 列焦点全名或选择错误: %q %v", w, name, err)
		}
	}
	s := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 80, height: 24, events: []tcell.Event{pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEscape)}}
	s.capture = func(string) { s.SetSize(35, 11) }
	if name, err := chooseNamespaceOnScreen(s, i18n.English, activation.NamespaceCandidates{Names: []string{"dev"}}, nil); name != "" || !errors.Is(err, interaction.ErrCancelled) {
		t.Errorf("缩小后提交了 %q: %v", name, err)
	}
}

func TestNamespacePickerStylesAndAlignment(t *testing.T) {
	allowTerminalColor(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 12)

	view := namespacePicker{Box: tview.NewBox(), search: tview.NewInputField(), lang: i18n.SimplifiedChinese,
		names: []string{"apps", "team"}, active: "team", hint: "在线命名空间不可用（权限不足），仅显示本地候选。", warning: true,
	}
	view.SetRect(0, 0, 100, 12)
	view.filter("")
	view.Draw(screen)
	assertPickerText(t, screen, 0, 0, "◆ KubeNav / 选择命名空间")
	assertPickerText(t, screen, 0, 1, "* 表示当前命名空间")
	assertPickerText(t, screen, 0, 2, view.hint)
	assertPickerText(t, screen, 2, 3, ">    apps")
	assertPickerText(t, screen, 2, 4, "  *  team")

	assertStyle := func(x, y int, wantFg tcell.Color, wantAttr tcell.AttrMask) {
		t.Helper()
		_, _, style, _ := screen.GetContent(x, y)
		wantBg := tcell.ColorDefault
		if y == 3 {
			wantBg = tcell.GetColor(presentation.RowBackground)
		}
		if fg, bg, attr := style.Decompose(); fg != wantFg || bg != wantBg || attr != wantAttr {
			t.Errorf("(%d, %d) 样式 %v %v %v；期望 %v %v %v", x, y, fg, bg, attr, wantFg, wantBg, wantAttr)
		}
	}
	assertStyle(0, 0, tcell.GetColor(presentation.GroupColor), tcell.AttrBold)
	assertStyle(99, 3, tcell.ColorDefault, tcell.AttrNone)
	assertStyle(0, 2, tcell.ColorYellow, tcell.AttrNone)
	assertStyle(2, 3, tcell.GetColor(presentation.RowText), tcell.AttrBold)
	assertStyle(7, 3, tcell.GetColor(presentation.RowText), tcell.AttrBold)
	assertStyle(7, 4, tcell.ColorDefault, tcell.AttrNone)

	view.lang, view.hint = i18n.English, ""
	view.names = []string{"apps"}
	view.filter("")
	screen.Clear()
	view.Draw(screen)
	assertPickerText(t, screen, 0, 11, "Enter Select  Esc Cancel  ? Help  ↑↓ Move  Type to filter")
	assertPickerText(t, screen, 0, 0, "◆ KubeNav / Choose a namespace")
	assertPickerText(t, screen, 2, 2, ">    apps")
	assertPickerText(t, screen, 0, 3, strings.Repeat(" ", 100))
}

type namespaceSelection struct {
	name string
	err  error
}

type namespaceSimulation struct {
	screen *pickerScreen
	frames chan string
	done   chan namespaceSelection
}

func simulateNamespacePicker(t *testing.T, a namespaceFixture, env string, events ...tcell.Event) namespaceSimulation {
	t.Helper()
	p := namespaceSimulation{
		frames: make(chan string, 16),
		done:   make(chan namespaceSelection, 1),
	}
	p.screen = &pickerScreen{
		SimulationScreen: tcell.NewSimulationScreen("UTF-8"),
		events:           events,
		capture: func(frame string) {
			select {
			case p.frames <- frame:
			default:
			}
		},
	}
	go func() {
		name, _, err := chooseNamespace(p.screen, a.lang, a.namespaces, env)
		p.done <- namespaceSelection{name, err}
	}()
	t.Cleanup(func() { _ = p.screen.PostEvent(pickerKey(tcell.KeyEscape)) })
	return p
}

func (p namespaceSimulation) press(t *testing.T, key tcell.Key) {
	t.Helper()
	if err := p.screen.PostEvent(pickerKey(key)); err != nil {
		t.Fatal(err)
	}
}

func TestNamespacePickerRefreshDoesNotBlockOrResetSelection(t *testing.T) {
	const env = "/local/config"
	const loading = "Loading namespaces from the server…"
	a := namespaceFixture{lang: i18n.English, namespaces: fakeNamespaces{
		localCandidates: func(got string) (activation.NamespaceCandidates, error) {
			if got != env {
				t.Errorf("LocalCandidates(%q), want %q", got, env)
			}
			return activation.NamespaceCandidates{Names: []string{"default", "ops-local", "ops-team"}, Current: "ops-team"}, nil
		},
		candidatesContext: func(ctx context.Context, got string, timeout time.Duration) (activation.NamespaceCandidates, error) {
			if got != env || timeout != interaction.DefaultProbeTimeout {
				t.Errorf("CandidatesContext(%q, %v), want (%q, %v)", got, timeout, env, interaction.DefaultProbeTimeout)
			}
			timer := time.NewTimer(2500 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return activation.NamespaceCandidates{}, ctx.Err()
			case <-timer.C:
				return activation.NamespaceCandidates{
					Names: []string{"api", "ops-east", "ops-server", "ops-team"}, Online: true,
				}, nil
			}
		},
	}}
	start := time.Now()
	p := simulateNamespacePicker(t, a, env, append(typedRunes("OPS"), pickerKey(tcell.KeyDown))...)
	select {
	case first := <-p.frames:
		elapsed := time.Since(start)
		t.Logf("首帧：%v", elapsed)
		if elapsed >= 300*time.Millisecond || !strings.Contains(first, "Choose a namespace") ||
			!strings.Contains(first, loading) || !strings.Contains(first, "ops-local") || !strings.Contains(first, "> *  ops-team") {
			t.Fatalf("首帧未及时显示本地候选、加载提示及当前标记：%v\n%s", elapsed, first)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("首帧未在 300ms 内显示")
	}
	deadline := time.After(4 * time.Second)
	for {
		select {
		case frame := <-p.frames:
			if strings.Contains(frame, loading) {
				continue
			}
			t.Logf("服务端候选：%v", time.Since(start))
			if !strings.Contains(frame, "Search: OPS") || !strings.Contains(frame, "ops-server") ||
				!strings.Contains(frame, "> *  ops-team") || strings.Contains(frame, "ops-local") ||
				strings.Contains(frame, "default") || strings.Contains(frame, "api") {
				t.Fatalf("刷新后未保留筛选或选择，或并非仅服务器候选：\n%s", frame)
			}
			p.press(t, tcell.KeyEnter)
			select {
			case got := <-p.done:
				if got.name != "ops-team" || got.err != nil {
					t.Fatalf("确认得到 %q、%v；期望 ops-team", got.name, got.err)
				}
			case <-deadline:
				t.Fatal("确认后未退出")
			}
			return
		case <-deadline:
			t.Fatal("未收到服务端候选")
		}
	}
}

func TestNamespacePickerCancelDuringRefresh(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tcell.Key
	}{
		{"escape", tcell.KeyEscape},
		{"ctrl-c", tcell.KeyCtrlC},
		{"select local", tcell.KeyEnter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{})
			cancelled := make(chan struct{})
			a := namespaceFixture{lang: i18n.English, namespaces: fakeNamespaces{
				localCandidates: func(string) (activation.NamespaceCandidates, error) {
					return activation.NamespaceCandidates{Names: []string{"local"}}, nil
				},
				candidatesContext: func(ctx context.Context, _ string, _ time.Duration) (activation.NamespaceCandidates, error) {
					close(started)
					<-ctx.Done()
					close(cancelled)
					return activation.NamespaceCandidates{}, ctx.Err()
				},
			}}
			p := simulateNamespacePicker(t, a, "")
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("未发起服务端请求")
			}
			start := time.Now()
			p.press(t, tc.key)
			deadline := time.After(300 * time.Millisecond)
			select {
			case result := <-p.done:
				t.Logf("按键至退出：%v", time.Since(start))
				if tc.key == tcell.KeyEnter {
					if result.name != "local" || result.err != nil {
						t.Fatalf("选择本地候选：得到 %+v", result)
					}
				} else if !errors.Is(result.err, interaction.ErrCancelled) {
					t.Fatalf("取消得到 %+v", result)
				}
			case <-deadline:
				t.Fatal("退出等待了服务端请求")
			}
			select {
			case <-cancelled:
			case <-deadline:
				t.Fatal("取消没有传到服务端请求")
			}
		})
	}
}

func TestNamespacePickerRefreshErrorKeepsLocalResults(t *testing.T) {
	a := namespaceFixture{lang: i18n.English, namespaces: fakeNamespaces{
		localCandidates: func(string) (activation.NamespaceCandidates, error) {
			return activation.NamespaceCandidates{Names: []string{"local-only"}}, nil
		},
		candidatesContext: func(context.Context, string, time.Duration) (activation.NamespaceCandidates, error) {
			return activation.NamespaceCandidates{Online: true, Names: []string{"discard-me"}}, errors.New("private error")
		},
	}}
	p := simulateNamespacePicker(t, a, "")
	deadline := time.After(3 * time.Second)
	for {
		select {
		case frame := <-p.frames:
			if strings.Contains(frame, "private error") || strings.Contains(frame, "discard-me") {
				t.Fatalf("刷新失败时展示了错误详情或无效候选：%s", frame)
			}
			if strings.Contains(frame, "Server namespaces unavailable; showing local candidates.") {
				p.press(t, tcell.KeyEnter)
			}
		case got := <-p.done:
			if got.err != nil || got.name != "local-only" {
				t.Fatalf("刷新失败后应仍可选择本地候选：%+v", got)
			}
			return
		case <-deadline:
			t.Fatal("未显示刷新失败提示或无法确认本地候选")
		}
	}
}

func TestNamespacePickerOfflineRefreshKeepsLocalResults(t *testing.T) {
	a := namespaceFixture{lang: i18n.SimplifiedChinese, namespaces: fakeNamespaces{
		localCandidates: func(string) (activation.NamespaceCandidates, error) {
			return activation.NamespaceCandidates{Names: []string{"local-only"}}, nil
		},
		candidatesContext: func(context.Context, string, time.Duration) (activation.NamespaceCandidates, error) {
			return activation.NamespaceCandidates{Names: []string{"discard-me"}, Reason: kube.Forbidden}, nil
		},
	}}
	p := simulateNamespacePicker(t, a, "")
	deadline := time.After(time.Second)
	select {
	case first := <-p.frames:
		// 模拟屏为宽字符的第二格插入占位空格。
		if !strings.Contains(strings.ReplaceAll(first, " ", ""), "正在从服务端加载命名空间…") {
			t.Fatalf("首帧缺少加载提示：\n%s", first)
		}
	case <-deadline:
		t.Fatal("未收到首帧")
	}
	select {
	case last := <-p.frames:
		if !strings.Contains(strings.ReplaceAll(last, " ", ""), "在线命名空间不可用（权限不足），仅显示本地候选。") ||
			!strings.Contains(last, "local-only") || strings.Contains(last, "discard-me") {
			t.Fatalf("离线刷新结果不正确：\n%s", last)
		}
	case <-deadline:
		t.Fatal("未收到离线提示")
	}
	p.press(t, tcell.KeyEscape)
	select {
	case got := <-p.done:
		if !errors.Is(got.err, interaction.ErrCancelled) {
			t.Fatalf("取消得到 %+v", got)
		}
	case <-deadline:
		t.Fatal("取消后未退出")
	}
}

func TestNamespacePickerClampsWhenSelectedNameDisappears(t *testing.T) {
	v := namespacePicker{
		search: tview.NewInputField().SetText("ops"),
		names:  []string{"ops-a", "ops-b", "ops-c"},
	}
	v.filter("ops")
	v.move(2)
	v.replaceNames([]string{"api", "ops-new"})
	if v.current != 0 || len(v.visible) != 1 || v.visible[0] != "ops-new" {
		t.Fatalf("选中项消失后列表为 %v，选中索引 %d", v.visible, v.current)
	}
	v.replaceNames(nil)
	if len(v.visible) != 0 || v.current != 0 || v.search.GetText() != "ops" {
		t.Fatalf("空服务端列表未覆盖旧候选或保留筛选：列表 %v，选中索引 %d，筛选 %q", v.visible, v.current, v.search.GetText())
	}
}
