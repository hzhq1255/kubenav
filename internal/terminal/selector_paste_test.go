package terminal

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestPickerBracketedPasteRemainsVisibleAndDoesNotConfirm(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: "alpha", Tags: []string{"x"}}},
		{Entry: model.Entry{ID: "g", Name: "gamma", Tags: []string{"x"}}},
	}
	for _, tc := range []struct {
		name, prefix, payload, wantQuery string
		wantBoth                         bool
	}{
		{name: "plain", payload: "gamma", wantQuery: "gamma"},
		{name: "trailing-CR", payload: "gamma\r", wantQuery: "gamma"},
		{name: "trailing-LF", payload: "gamma\n", wantQuery: "gamma"},
		{name: "trailing-CRLF", payload: "gamma\r\n", wantQuery: "gamma"},
		{name: "append-to-query", prefix: "gam", payload: "ma\r", wantQuery: "gamma"},
		{name: "embedded-line-break", prefix: "x", payload: "gamma\rx", wantQuery: "x", wantBoth: true},
		{name: "embedded-LF", prefix: "x", payload: "gam\nma", wantQuery: "x", wantBoth: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 80, height: 24,
				events: typedRunes(tc.prefix)}
			var finalFrame string
			var postErr error
			var pasted bool
			screen.capture = func(frame string) {
				if !pasted && len(screen.events) == 0 {
					pasted = true
					// tview 收齐括号粘贴后才重绘；按真实终端的键码投递 CR 和 LF。
					events := []tcell.Event{tcell.NewEventPaste(true)}
					for _, r := range tc.payload {
						if r == '\n' {
							events = append(events, tcell.NewEventKey(tcell.KeyCtrlJ, 0, tcell.ModCtrl))
						} else {
							events = append(events, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
						}
					}
					events = append(events, tcell.NewEventPaste(false), pickerKey(tcell.KeyEscape))
					for _, event := range events {
						if err := screen.PostEvent(event); err != nil {
							postErr = err
							break
						}
					}
				}
				finalFrame = frame
			}
			got, err := runPicker(t, rows, screen)
			if postErr != nil {
				t.Fatalf("投递粘贴事件: %v", postErr)
			}
			if !errors.Is(err, interaction.ErrCancelled) || got.ID != "" {
				t.Fatalf("粘贴不应确认，最后的 Esc 应取消：ID=%q, err=%v", got.ID, err)
			}

			var query string
			for line := range strings.SplitSeq(finalFrame, "\n") {
				if value, ok := strings.CutPrefix(line, "Search: "); ok {
					query = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "Ctrl-U Clear"))
					break
				}
			}
			if query != tc.wantQuery {
				t.Errorf("搜索框应显示 %q，得到 %q", tc.wantQuery, query)
			}
			wantCount := "1–1 / 1"
			if tc.wantBoth {
				wantCount = "1–2 / 2"
			}
			if !strings.Contains(finalFrame, wantCount) ||
				!strings.Contains(finalFrame, "gamma") ||
				strings.Contains(finalFrame, "alpha") != tc.wantBoth {
				t.Errorf("搜索框 %q 与候选不一致，预期计数 %s：\n%s", query, wantCount, finalFrame)
			}
		})
	}
}

func TestPickerPassesCtrlJOutsidePasteThrough(t *testing.T) {
	screen := &selectorPasteScreen{Screen: tcell.NewSimulationScreen("UTF-8")}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()

	ctrlJ := tcell.NewEventKey(tcell.KeyCtrlJ, 0, tcell.ModCtrl)
	for _, event := range []tcell.Event{ctrlJ, tcell.NewEventPaste(true), tcell.NewEventPaste(false), ctrlJ} {
		if err := screen.PostEvent(event); err != nil {
			t.Fatal(err)
		}
		if got := screen.PollEvent(); got != event {
			t.Fatalf("粘贴外的 Ctrl-J 和粘贴边界事件应原样透传：得到 %v，期望 %v", got, event)
		}
	}
}

type failedPickerInitScreen struct{ tcell.Screen }

func (failedPickerInitScreen) Init() error { return errors.New("screen init failed") }

func TestPickerFallsBackWhenScreenCannotInitialize(t *testing.T) {
	a := app{lang: locale.English, environment: pickerEnvironment{}}
	if _, err := a.chooseOnScreen(failedPickerInitScreen{}, nil, "Choose a context"); !errors.Is(err, errSelectorUnavailable) {
		t.Fatalf("屏幕初始化失败应触发编号菜单回退：%v", err)
	}
}
