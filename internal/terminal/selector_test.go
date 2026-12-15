package terminal

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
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
	if !errors.Is(err, errCancelled) {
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
	rows := []directory.Item{
		{Entry: catalog.Entry{Name: "shared", ID: strings.Repeat("a", 32)}, Server: "https://example.invalid"},
		{Entry: catalog.Entry{Name: "shared", ID: strings.Repeat("b", 32)}, Server: "https://example.invalid"},
	}
	view := selectorView{rows: rows}
	for i, want := range []string{"shared #1", "shared #2"} {
		if got := view.optionName(i, 28); got != want {
			t.Fatalf("重名条目的编号或显示有误: %q", got)
		}
	}
	got, err := drivePicker(t, rows, pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter))
	if err != nil || got.ID != rows[1].ID {
		t.Fatalf("同名条目未按原始选择返回: ID=%q, err=%v", got.ID, err)
	}
}

func TestPickerFiltersRawValuesAndHandlesCancel(t *testing.T) {
	rows := []directory.Item{
		{Entry: catalog.Entry{Name: "prod", ID: strings.Repeat("a", 32), Context: "ctx-prod"},
			Server: "https://10.10.101.41:6443", User: "operator-a", Namespace: "apps"},
		{Entry: catalog.Entry{Name: "stage", ID: strings.Repeat("b", 32), Context: "ctx-stage", Group: "west", Tags: []string{"blue"}},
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
		if _, err := drivePicker(t, rows, append(typedRunes("aaaaaaa"), pickerKey(tcell.KeyEnter), pickerKey(key))...); !errors.Is(err, errCancelled) {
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
	rows := []directory.Item{
		{Entry: catalog.Entry{ID: "west", Name: "E\u0301" + strings.Repeat("环境", 20), Context: "原环境"},
			Server: "https://" + strings.Repeat("a", 80) + ".invalid:6443", User: "ref\nadmin", Namespace: "开发区"},
		{Entry: catalog.Entry{ID: "east", Name: "east[red]", Context: "东环境"}},
	}
	for locale, lang := range map[string]language{"en": english, "zh-CN": simplifiedChinese} {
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
				assertPickerText(t, screen, 0, 1, lang.text("* = global default"))
				assertPickerText(t, screen, selectorNameX, 2, lang.text("Name"))
				assertPickerText(t, screen, 2, 3, ">")
				assertPickerText(t, screen, selectorNameX, 3, "E\u0301")
				assertPickerText(t, screen, selectorMarkerX, 4, "*")
				assertPickerText(t, screen, selectorNameX, 4, "east[red]")
				header := pickerText(screen, 0, 2, width)
				if strings.Contains(header, lang.text("Context")) != (width >= uiNarrow) ||
					strings.Contains(header, lang.text("API Server")) != (width >= uiWide) ||
					strings.Contains(header, lang.text("Tags")) {
					t.Errorf("候选列不符合断点或空列规则: %q", header)
				}
				row := pickerText(screen, 0, 3, width)
				if !strings.Contains(row, "…") || strings.Contains(row, "│") ||
					width >= uiWide && (!strings.Contains(row, "https://") || !strings.Contains(row, ":6443")) {
					t.Errorf("按字格中截地址或尾截名称，不画格线: %q", row)
				}
				assertFocus := func(want tcell.Color) {
					t.Helper()
					_, _, style, _ := screen.GetContent(2, 3)
					if fg, bg, attr := style.Decompose(); fg != want || bg != tcell.ColorDefault || attr != tcell.AttrBold {
						t.Errorf("焦点样式得到 %v，期望 %v", style, want)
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

func TestPickerResizesWithSelectionAndPages(t *testing.T) {
	rows := make([]directory.Item, 55)
	for i := range rows {
		rows[i] = directory.Item{
			Entry:     catalog.Entry{ID: fmt.Sprintf("%032x", i+1), Name: fmt.Sprintf("context-%02d", i+1)},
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
	if err != nil || got.ID != rows[47].ID {
		t.Errorf("选择应在缩放后保持，再前进一页: ID=%q, err=%v", got.ID, err)
	}
	if len(frames) < 5 || !strings.Contains(frames[2], "Selected context") ||
		!strings.Contains(frames[2], "team-02") || !strings.Contains(frames[2], ">    context-02") ||
		strings.Contains(frames[2], rows[10].Name) || frames[1] != frames[3] ||
		!strings.Contains(frames[4], "↑") || !strings.Contains(frames[4], ">    context-48") {
		t.Errorf("缩放、页码或窄版详情未保持选择: %v 帧", len(frames))
	}
}

func TestTinyPickerDoesNotConfirmInvisibleSelection(t *testing.T) {
	rows := []directory.Item{{Entry: catalog.Entry{ID: "a", Name: "entry"}}}
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 35, height: 11,
		events: []tcell.Event{pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEscape)}}
	if _, err := runPicker(t, rows, screen); !errors.Is(err, errCancelled) {
		t.Fatalf("极窄选择器不应接受确认: %v", err)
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
	if got := pickerText(screen, x, y, cellWidth(want)); got != want {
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
		cells, width, height := s.GetContents()
		var frame strings.Builder
		for y := 0; y < height; y++ {
			for _, cell := range cells[y*width : (y+1)*width] {
				if len(cell.Runes) == 0 {
					frame.WriteByte(' ')
				} else {
					frame.WriteString(string(cell.Runes))
				}
			}
			frame.WriteByte('\n')
		}
		s.capture(frame.String())
	}
	if len(s.events) > 0 {
		_ = s.PostEvent(s.events[0])
		s.events = s.events[1:]
	}
}

func drivePicker(t *testing.T, rows []directory.Item, events ...tcell.Event) (directory.Item, error) {
	t.Helper()
	return runPicker(t, rows, &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), events: events})
}

type pickerEnvironment struct{ activation.Environment }

func (pickerEnvironment) DefaultID() string { return "" }

func runPicker(t *testing.T, rows []directory.Item, screen *pickerScreen) (directory.Item, error) {
	t.Helper()
	type result struct {
		item directory.Item
		err  error
	}
	done := make(chan result, 1)
	go func() {
		item, err := (app{lang: english, environment: pickerEnvironment{}}).chooseOnScreen(screen, rows, "Choose a context")
		done <- result{item, err}
	}()
	select {
	case got := <-done:
		return got.item, got.err
	case <-time.After(3 * time.Second):
		_ = screen.PostEvent(pickerKey(tcell.KeyEscape))
		t.Fatal("选择器未响应")
		return directory.Item{}, nil
	}
}
