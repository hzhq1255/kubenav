package terminal

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
)

func TestPickerBracketedPasteRemainsVisibleAndDoesNotConfirm(t *testing.T) {
	rows := []directory.Item{
		{Entry: catalog.Entry{ID: "a", Name: "alpha", Tags: []string{"x"}}},
		{Entry: catalog.Entry{ID: "g", Name: "gamma", Tags: []string{"x"}}},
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
					// tview 收齐括号粘贴后才重绘；一次投递整段，CR 对应实际的 Enter 事件。
					events := []tcell.Event{tcell.NewEventPaste(true)}
					events = append(events, typedRunes(tc.payload)...)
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
			if !errors.Is(err, errCancelled) || got.ID != "" {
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
