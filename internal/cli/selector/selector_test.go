package selector

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestPickerKeepsStableIDForIdenticalNames(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{Name: "shared", ID: strings.Repeat("a", 32)}, Server: "https://example.invalid"},
		{Entry: model.Entry{Name: "shared", ID: strings.Repeat("b", 32)}, Server: "https://example.invalid"},
	}
	view := selectorView{rows: rows}
	view.filter("")
	view.layout(80)
	for i, want := range []string{"shared #1", "shared #2"} {
		if got := view.cells[i][0]; got != want {
			t.Fatalf("重名条目的编号或显示有误: %q", got)
		}
	}
	got, err := drivePicker(t, rows, pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter))
	if err != nil || got.ID != rows[1].ID {
		t.Fatalf("同名条目未按原始选择返回: ID=%q, err=%v", got.ID, err)
	}
}

func TestPickerFiltersRawValuesAndHandlesCancel(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{Name: "prod", ID: strings.Repeat("a", 32), Context: "ctx-prod"},
			Server: "https://10.10.101.41:6443", User: "operator-a", Namespace: "apps"},
		{Entry: model.Entry{Name: "stage", ID: strings.Repeat("b", 32), Context: "ctx-stage", Group: "west", Tags: []string{"blue"}},
			Server: "https://10.10.101.57:6443", User: "operator-b", Namespace: "staging"},
	}
	for term, want := range map[string]int{
		"10.10.101.41": 0, "ctx-stage": 1, "operator-b": 1, "staging": 1, "west blue": 1, "PROD 10.10": 0,
	} {
		got, err := drivePicker(t, rows, append(typedRunes(term), pickerKey(tcell.KeyEnter))...)
		if err != nil || got.ID != rows[want].ID {
			t.Errorf("按 %q 过滤应选中第 %d 项: ID=%q, err=%v", term, want+1, got.ID, err)
		}
	}
	for _, key := range []tcell.Key{tcell.KeyEscape, tcell.KeyCtrlC} {
		if _, err := drivePicker(t, rows, append(typedRunes("aaaaaaa"), pickerKey(tcell.KeyEnter), pickerKey(key))...); !errors.Is(err, interaction.ErrCancelled) {
			t.Errorf("不按隐藏 ID 筛选，无匹配项不确认: %v", err)
		}
	}
	got, err := drivePicker(t, rows, tcell.NewEventKey(tcell.KeyRune, 'z', tcell.ModNone),
		pickerKey(tcell.KeyBackspace2), pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter))
	if err != nil || got.ID != rows[1].ID {
		t.Errorf("清除无匹配查询后应恢复列表: ID=%q, err=%v", got.ID, err)
	}
}

func TestPickerResizesWithSelectionAndPages(t *testing.T) {
	rows := make([]environment.Item, 55)
	for i := range rows {
		rows[i] = environment.Item{
			Entry:     model.Entry{ID: fmt.Sprintf("%032x", i+1), Name: fmt.Sprintf("context-%02d", i+1)},
			Namespace: fmt.Sprintf("team-%02d", i+1),
		}
	}
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 120, height: 50}
	var frames []string
	screen.capture = func(frame string) {
		// 延迟到达的同尺寸重绘不代表翻页完成。保留每一次不同的画面供下方断言。
		if len(frames) > 0 && frames[len(frames)-1] == frame {
			return
		}
		frames = append(frames, frame)
		switch len(frames) {
		case 1:
			_ = screen.PostEvent(pickerKey(tcell.KeyDown))
		case 2:
			screen.SetSize(60, 20)
			_ = screen.PostEvent(tcell.NewEventResize(60, 20))
		case 3:
			screen.SetSize(120, 50)
			_ = screen.PostEvent(tcell.NewEventResize(120, 50))
		case 4:
			// 模拟缩放后的额外重绘，仍须等焦点移到第 40 项才确认。
			_ = screen.PostEvent(pickerKey(tcell.KeyLeft))
			_ = screen.PostEvent(pickerKey(tcell.KeyPgDn))
		case 5:
			_ = screen.PostEvent(pickerKey(tcell.KeyEnter))
		}
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != rows[39].ID {
		t.Errorf("选择应在缩放后保持，再前进一页: ID=%q, err=%v", got.ID, err)
	}
	if len(frames) < 5 || !strings.Contains(frames[2], "◇ context-02") ||
		!strings.Contains(frames[2], "team-02") || !strings.Contains(frames[2], ">    context-02") ||
		strings.Contains(frames[2], rows[13].Name) || frames[1] != frames[3] ||
		!strings.Contains(frames[4], "↑") || !strings.Contains(frames[4], ">    context-40") {
		t.Errorf("缩放、页码或窄版详情未保持选择: %v 帧", len(frames))
	}
}

func TestTinyPickerDoesNotConfirmInvisibleSelection(t *testing.T) {
	rows := []environment.Item{{Entry: model.Entry{ID: "a", Name: "entry"}}}
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 35, height: 11,
		events: []tcell.Event{pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEscape)}}
	if _, err := runPicker(t, rows, screen); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("极窄选择器不应接受确认: %v", err)
	}
}

func TestPickerIgnoresHiddenInputDuringResize(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: "alpha"}},
		{Entry: model.Entry{ID: "b", Name: "beta-1"}},
		{Entry: model.Entry{ID: "c", Name: "beta-2"}},
	}
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 80, height: 18}
	var frames []string
	screen.capture = func(frame string) {
		frames = append(frames, frame)
		var event tcell.Event
		switch len(frames) {
		case 1:
			event = typedRunes("b")[0]
		case 2:
			event = pickerKey(tcell.KeyDown)
		case 3:
			screen.SetSize(35, 11)
			event = pickerKey(tcell.KeyUp)
		case 4:
			event = typedRunes("x")[0]
		case 5:
			event = typedRunes("?")[0]
		case 6:
			event = pickerKey(tcell.KeyEnter)
		case 7:
			screen.SetSize(80, 18)
			event = tcell.NewEventResize(80, 18)
		case 8:
			event = pickerKey(tcell.KeyEnter)
		}
		if event != nil {
			_ = screen.PostEvent(event)
		}
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != "c" || len(frames) < 8 {
		t.Fatalf("小窗口不能改变或确认隐藏选择: ID=%q, err=%v, %d 帧", got.ID, err, len(frames))
	}
	if !strings.Contains(frames[3], "36 × 12") || frames[2] != frames[7] {
		t.Error("放大提示应写出尺寸，恢复后应保留查询和焦点")
	}
}

func TestPickerClearsSearchAndKeepsHelpAvailable(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: "alpha"}},
		{Entry: model.Entry{ID: "b", Name: "beta"}},
	}
	var frames []string
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 36, height: 12,
		events: []tcell.Event{typedRunes("z")[0], typedRunes("?")[0], pickerKey(tcell.KeyEnd), typedRunes("?")[0],
			pickerKey(tcell.KeyBackspace2), pickerKey(tcell.KeyEnd), typedRunes("/")[0], pickerKey(tcell.KeyCtrlU),
			pickerKey(tcell.KeyEnd), pickerKey(tcell.KeyEnter)},
		capture: func(frame string) { frames = append(frames, frame) },
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != "b" || len(frames) < 10 {
		t.Fatalf("清空后应返回列表，并恢复 End 跳转末项: ID=%q, err=%v, %d 帧", got.ID, err, len(frames))
	}
	for _, assertion := range []struct {
		frame int
		text  string
	}{
		{0, "Enter Select  Esc Cancel  ? Help"}, {0, "Tab Full details"}, {1, "No matching contexts"}, {1, "Ctrl-U"},
		{2, "Keyboard shortcuts"}, {2, "Home/End"}, {3, "Esc / Ctrl-C"},
		{6, ">    beta"}, {7, "Ctrl-U Clear"}, {9, ">    beta"},
	} {
		if !strings.Contains(frames[assertion.frame], assertion.text) {
			t.Errorf("第 %d 帧缺少 %q\n%s", assertion.frame, assertion.text, frames[assertion.frame])
		}
	}
	if strings.Contains(frames[1], "Enter Select") || strings.Contains(frames[5], "Ctrl-U Clear") || strings.Contains(frames[8], "Ctrl-U Clear") {
		t.Error("零匹配不应提示确认，退格或 Ctrl-U 清空后搜索输入不应残留")
	}
}
