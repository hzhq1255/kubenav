package terminal

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func TestSwitchMenuShowsNamesWithoutFullIDs(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".example.invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	output, err := attempt("q\n")
	if !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("取消切换菜单: %v", err)
	}
	for _, want := range []string{"Global default", "1. alpha", "2. beta", "https://alpha.example.invalid", "https://beta.example.invalid"} {
		if !strings.Contains(output, want) {
			t.Errorf("切换菜单缺少 %q: %s", want, output)
		}
	}
	for _, row := range entries(t, env.store) {
		if strings.Contains(output, row.ID) {
			t.Errorf("切换菜单显示了完整 ID: %s", output)
		}
	}
}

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

func TestPickerLayoutsAndStyles(t *testing.T) {
	allowTerminalColor(t)
	rows := []environment.Item{
		{Entry: model.Entry{ID: "west", Name: "E\u0301" + strings.Repeat("环境", 20), Context: "原环境"},
			Server: "https://" + strings.Repeat("a", 80) + ".invalid:6443", User: "ref\nadmin", Namespace: "开发区"},
		{Entry: model.Entry{ID: "east", Name: "east[red]", Context: "东环境"}},
	}
	for locale, lang := range map[string]locale.Language{"en": locale.English, "zh-CN": locale.SimplifiedChinese} {
		for _, width := range []int{60, 71, 72, 80, 111, 112, 120} {
			t.Run(fmt.Sprintf("%s/%d", locale, width), func(t *testing.T) {
				screen := tcell.NewSimulationScreen("UTF-8")
				if err := screen.Init(); err != nil {
					t.Fatal(err)
				}
				defer screen.Fini()
				screen.SetSize(width, 18)
				view := selectorView{Box: tview.NewBox(), lang: lang, rows: rows, defaultID: "east"}
				view.SetRect(0, 0, width, 18)
				view.filter("")
				view.Draw(screen)
				assertPickerText(t, screen, 0, 1, "1–2 / 2  "+lang.Text("* = global default"))
				assertPickerText(t, screen, selectorNameX, 2, lang.Text("Name"))
				assertPickerText(t, screen, 2, 3, ">")
				assertPickerText(t, screen, selectorNameX, 3, "E\u0301")
				assertPickerText(t, screen, selectorMarkerX, 4, "*")
				assertPickerText(t, screen, selectorNameX, 4, "east[red]")
				header := pickerText(screen, 0, 2, width)
				if strings.Contains(header, lang.Text("Context")) != (width >= presentation.Narrow) ||
					strings.Contains(header, lang.Text("API Server")) != (width >= presentation.Wide) ||
					strings.Contains(header, lang.Text("Tags")) {
					t.Errorf("候选列不符合断点或空列规则: %q", header)
				}
				row := pickerText(screen, 0, 3, width)
				if !strings.Contains(row, "…") || strings.Contains(row, "│") ||
					width >= presentation.Wide && (!strings.Contains(row, "https://") || !strings.Contains(row, ":6443")) {
					t.Errorf("按字格中截地址或尾截名称，不画格线: %q", row)
				}
				assertFocus := func(want tcell.Color) {
					t.Helper()
					_, _, style, _ := screen.GetContent(2, 3)
					if fg, bg, attr := style.Decompose(); fg != want || bg != tcell.ColorDefault || attr != tcell.AttrBold {
						t.Errorf("焦点样式得到 %v，期望 %v", style, want)
					}
					_, _, style, _ = screen.GetContent(selectorNameX, 3)
					if style.Underline(false) != tcell.StyleDefault.Foreground(want).Bold(true) || style == style.Underline(false) {
						t.Errorf("焦点名称应使用焦点色、加粗和下划线: %v", style)
					}
				}
				assertFocus(tcell.ColorAqua)
				for _, noColor := range []string{"", "1"} {
					t.Setenv("NO_COLOR", noColor)
					screen.Clear()
					view.Draw(screen)
					assertFocus(tcell.ColorDefault)
					if got := pickerText(screen, 0, 3, width); got != row {
						t.Errorf("色彩能力不应影响文字布局: %q / %q", row, got)
					}
				}
			})
		}
	}
}

func TestPickerFitsShortColumnsAndLongTags(t *testing.T) {
	allowTerminalColor(t)
	const tags = "研发平台, 华东生产环境, release-candidate"
	rows := make([]environment.Item, 10)
	for i := range rows {
		rows[i] = environment.Item{
			Entry: model.Entry{ID: fmt.Sprint(i), Name: fmt.Sprintf("环境%d", i), Context: "开发",
				Group: "平台", Tags: strings.Split(tags, ", ")},
			Server: "https://dev.invalid:6443", Namespace: "研发", User: "ops",
		}
	}
	for _, width := range []int{60, 80, 120, 275} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, 20)
			v := selectorView{Box: tview.NewBox(), lang: locale.SimplifiedChinese, rows: rows, defaultID: "1"}
			v.SetRect(0, 0, width, 20)
			v.filter("")
			v.Draw(screen)
			row := pickerText(screen, 0, 3, width)
			hint := pickerText(screen, 0, 13, width)
			if !strings.Contains(hint, v.lang.Text("Tab Full details")) ||
				strings.Contains(hint, v.lang.Text("Selected context")) != (width < presentation.Wide) {
				t.Errorf("仅在有补充字段时显示摘要标题: %q", hint)
			}
			if width == 275 && (!strings.Contains(row, tags) || render.Width(strings.TrimRight(row, " ")) > 140) {
				t.Errorf("短列不应挤占标签空间或横跨全屏: %q", row)
			}
			t.Setenv("NO_COLOR", "1")
			v.current = 1
			screen.Clear()
			v.Draw(screen)
			assertPickerText(t, screen, 2, 4, "> *")
			if got := pickerText(screen, 0, 3, width); got != strings.Replace(row, ">", " ", 1) {
				t.Errorf("移动焦点及去色后列布局改变: %q / %q", got, row)
			}
		})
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
			_ = screen.PostEvent(pickerKey(tcell.KeyPgDn))
		case 5:
			_ = screen.PostEvent(pickerKey(tcell.KeyEnter))
		}
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != rows[44].ID {
		t.Errorf("选择应在缩放后保持，再前进一页: ID=%q, err=%v", got.ID, err)
	}
	if len(frames) < 5 || !strings.Contains(frames[2], "Selected context") ||
		!strings.Contains(frames[2], "team-02") || !strings.Contains(frames[2], ">    context-02") ||
		strings.Contains(frames[2], rows[13].Name) || frames[1] != frames[3] ||
		!strings.Contains(frames[4], "↑") || !strings.Contains(frames[4], ">    context-45") {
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

func TestPickerDistinguishesClippedRowsAndKeepsInvalidStatus(t *testing.T) {
	prefix := strings.Repeat("环境", 24)
	server := "https://" + strings.Repeat("a", 40)
	tail := strings.Repeat("b", 20) + ".invalid:6443"
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: prefix + "甲", Context: "shared"}, Server: server + "a" + tail, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "b", Name: prefix + "乙", Context: "shared"}, Server: server + "b" + tail, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "c", Name: "已损坏"}, ConfigProblem: errors.New("不应显示的底层诊断")},
	}
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, 18)
			v := selectorView{Box: tview.NewBox(), lang: locale.SimplifiedChinese, rows: rows, defaultID: "c"}
			v.SetRect(0, 0, width, 18)
			v.filter("")
			v.Draw(screen)
			for i, suffix := range []string{"… #1", "… #2"} {
				if row := pickerText(screen, selectorNameX, 3+i, width-selectorNameX); !strings.Contains(row, suffix) {
					t.Errorf("截断碰撞没有可见的稳定编号: %q", row)
				}
			}
			if row := pickerText(screen, 0, 5, width); !strings.Contains(row, "配置无效") || strings.Contains(row, "底层诊断") {
				t.Errorf("应显示短状态而不是原始诊断: %q", row)
			}
		})
	}
}

func TestWidePickerShowsFullValuesBeforeSelection(t *testing.T) {
	name := strings.Repeat("long-name-", 8) + "target"
	server := "https://" + strings.Repeat("a", 70) + ".example.invalid:6443"
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: name, Context: "prod-ctx"}, Server: server, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "b", Name: "other"}},
	}
	var frames []string
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 120, height: 18,
		events:  []tcell.Event{pickerKey(tcell.KeyTab), pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyTab), pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter)},
		capture: func(frame string) { frames = append(frames, frame) },
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != "b" || len(frames) < 5 {
		t.Fatalf("详情中的 Enter 不应确认；返回后可选其他项: ID=%q, err=%v, %d 帧", got.ID, err, len(frames))
	}
	for _, want := range []string{"Tab Full details", "Name: " + name, "API Server: " + server} {
		if !strings.Contains(frames[0], want) {
			t.Errorf("宽屏摘要未显示 %q", want)
		}
	}
	for _, want := range []string{"Name: " + name, "API Server: " + server, "Context: prod-ctx", "User: ops", "Namespace: default (implicit)"} {
		if !strings.Contains(frames[1], want) {
			t.Errorf("确认前的完整详情缺少 %q", want)
		}
	}
}

func TestNumberedPickerRejectsHiddenNumbersAndKeepsExplicitID(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://api."+strings.ToLower(name)+".invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	var alpha string
	for _, entry := range entries(t, env.store) {
		if entry.Name == "Alpha" {
			alpha = entry.ID
		}
	}
	if alpha == "" {
		t.Fatal("缺少 Alpha 条目")
	}
	for _, query := range []string{"/Beta", "/nothing"} {
		var out, stderr bytes.Buffer
		err := run([]string{"use"}, strings.NewReader(query+"\n1\n"), &out, &stderr)
		if err == nil || err.Error() != "invalid selection" || out.Len() != 0 {
			t.Fatalf("%s 后不能执行旧编号：err=%v, stdout=%q", query, err, out.String())
		}
		if query == "/nothing" && !strings.Contains(stderr.String(), "/ to clear") {
			t.Errorf("零匹配应提示恢复操作：%s", stderr.String())
		}
	}
	var menu bytes.Buffer
	a := newApp(env.home, env.store)
	a.terminal = true // 输入来自用户，但菜单写入普通 writer，触发行式回退。
	a.console = console{in: bufio.NewReader(strings.NewReader("/api.beta.invalid\n1\n2\n")), out: &menu}
	got, err := a.choose("")
	if err != nil || got.Name != "Beta" || !strings.Contains(menu.String(), "Invalid selection.") {
		t.Fatalf("API 搜索应匹配 Beta，拒绝 Alpha 后就地重试: %+v %v\n%s", got, err, &menu)
	}
	a.console.in.Reset(strings.NewReader("/nothing\n" + alpha + "\n"))
	got, err = a.choose("")
	if err != nil || got.ID != alpha {
		t.Fatalf("完整 ID 应独立于菜单过滤: ID=%q, err=%v", got.ID, err)
	}
	a.console.in.Reset(strings.NewReader("/nothing\n/\n1\n"))
	got, err = a.choose("")
	if err != nil || got.ID != alpha {
		t.Fatalf("/ 应清除搜索，恢复原编号: ID=%q, err=%v", got.ID, err)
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
		{6, ">    beta"}, {7, "Search:"}, {9, ">    beta"},
	} {
		if !strings.Contains(frames[assertion.frame], assertion.text) {
			t.Errorf("第 %d 帧缺少 %q\n%s", assertion.frame, assertion.text, frames[assertion.frame])
		}
	}
	if strings.Contains(frames[1], "Enter Select") || strings.Contains(frames[5], "Search:") || strings.Contains(frames[8], "Search:") {
		t.Error("零匹配不应提示确认，退格或 Ctrl-U 清空后搜索输入不应残留")
	}
}

func TestNarrowPickerScrollsDetailsWithoutClipping(t *testing.T) {
	server := "https://" + strings.Repeat("a", 260) + ".example.invalid:6443"
	rows := []environment.Item{{
		Entry:  model.Entry{ID: "a", Name: strings.Repeat("环境", 80), Context: "prod-ctx"},
		Server: server, User: "operator", NamespaceImplicit: true,
	}}
	var frames []string
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 60, height: 12,
		events:  []tcell.Event{pickerKey(tcell.KeyTab), pickerKey(tcell.KeyEnd), pickerKey(tcell.KeyEscape)},
		capture: func(frame string) { frames = append(frames, frame) },
	}
	if _, err := runPicker(t, rows, screen); !errors.Is(err, interaction.ErrCancelled) || len(frames) < 3 {
		t.Fatalf("详情内应能滚动、取消: %v, %d 帧", err, len(frames))
	}
	if !strings.Contains(frames[0], "Tab Full details") ||
		!strings.Contains(frames[1], "API Server:") || !strings.Contains(frames[1], "https://") || strings.Contains(frames[1], "…") {
		t.Errorf("摘要应提示完整详情，详情应折行而不是省略：\n%s\n%s", frames[0], frames[1])
	}
	for _, want := range []string{".example.invalid:6443", "Context: prod-ctx", "Namespace: default (implicit)", "User: operator"} {
		if !strings.Contains(frames[2], want) {
			t.Errorf("滚动到底后缺少完整字段 %q\n%s", want, frames[2])
		}
	}
}

func typedRunes(text string) []tcell.Event {
	events := make([]tcell.Event, 0, len(text))
	for _, r := range text {
		events = append(events, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	return events
}

func assertPickerText(t *testing.T, screen tcell.Screen, x, y int, want string) {
	t.Helper()
	if got := pickerText(screen, x, y, render.Width(want)); got != want {
		t.Errorf("(%d, %d) 得到 %q，期望 %q", x, y, got, want)
	}
}

func pickerText(screen tcell.Screen, x, y, width int) string {
	var text strings.Builder
	for end := x + width; x < end; {
		r, combining, _, cells := screen.GetContent(x, y)
		text.WriteRune(r)
		text.WriteString(string(combining))
		x += max(1, cells)
	}
	return text.String()
}

func pickerKey(key tcell.Key) tcell.Event { return tcell.NewEventKey(key, 0, tcell.ModNone) }

// 首帧画完后投递按键，避免异步初始化时丢失测试事件。
type pickerScreen struct {
	tcell.SimulationScreen
	width, height int
	events        []tcell.Event
	capture       func(string)
}

func (s *pickerScreen) Init() error {
	if err := s.SimulationScreen.Init(); err != nil {
		return err
	}
	if s.width > 0 {
		s.SetSize(s.width, s.height)
	}
	return nil
}

func (s *pickerScreen) Show() {
	s.SimulationScreen.Show()
	if s.capture != nil {
		width, height := s.Size()
		var frame strings.Builder
		for y := 0; y < height; y++ {
			// 跳过宽字符的续格；模拟屏的物理续格可能还留有前一帧的内容。
			frame.WriteString(pickerText(s, 0, y, width))
			frame.WriteByte('\n')
		}
		s.capture(frame.String())
	}
	if len(s.events) > 0 {
		_ = s.PostEvent(s.events[0])
		s.events = s.events[1:]
	}
}

func drivePicker(t *testing.T, rows []environment.Item, events ...tcell.Event) (environment.Item, error) {
	t.Helper()
	return runPicker(t, rows, &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), events: events})
}

type pickerEnvironment struct{ activation.Environment }

func (pickerEnvironment) DefaultID() string { return "" }

func runPicker(t *testing.T, rows []environment.Item, screen *pickerScreen) (environment.Item, error) {
	t.Helper()
	type result struct {
		item environment.Item
		err  error
	}
	done := make(chan result, 1)
	go func() {
		item, err := (app{lang: locale.English, environment: pickerEnvironment{}}).chooseOnScreen(screen, rows, "Choose a context")
		done <- result{item, err}
	}()
	select {
	case got := <-done:
		return got.item, got.err
	case <-time.After(3 * time.Second):
		_ = screen.PostEvent(pickerKey(tcell.KeyEscape))
		t.Fatal("选择器未响应")
		return environment.Item{}, nil
	}
}
