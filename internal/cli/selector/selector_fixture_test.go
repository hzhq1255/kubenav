package selector

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type pickerTTY struct {
	tcell.Tty
	size tcell.WindowSize
	err  error
}

func (p pickerTTY) WindowSize() (tcell.WindowSize, error) { return p.size, p.err }

type ttyScreen struct {
	*pickerScreen
	tty pickerTTY
}

func (s ttyScreen) Tty() (tcell.Tty, bool) { return s.tty, true }

func TestPickerConfirmBeforeResizeEvent(t *testing.T) {
	for _, tc := range []struct {
		tty  pickerTTY
		want error
	}{
		{pickerTTY{size: tcell.WindowSize{Width: 35, Height: 11}}, interaction.ErrCancelled},
		{pickerTTY{size: tcell.WindowSize{Width: 60, Height: 24}}, interaction.ErrCancelled},
		{pickerTTY{err: os.ErrClosed}, interaction.ErrCancelled},
		{pickerTTY{size: tcell.WindowSize{Width: 80, Height: 24}}, nil},
	} {
		screen := func() ttyScreen {
			return ttyScreen{&pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 80, height: 24, events: []tcell.Event{pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEscape)}}, tc.tty}
		}
		_, err := chooseNamespaceOnScreen(screen(), i18n.English, activation.NamespaceCandidates{Names: []string{"dev"}}, nil)
		if !errors.Is(err, tc.want) {
			t.Errorf("ns 实际尺寸 %+v: %v，期望 %v", tc.tty, err, tc.want)
		}
		row := environment.Item{}
		row.Name = "dev"
		_, err = choose(screen(), i18n.English, func() string { return "" }, []environment.Item{row}, "Choose a context", false)
		if !errors.Is(err, tc.want) {
			t.Errorf("环境实际尺寸 %+v: %v，期望 %v", tc.tty, err, tc.want)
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

func runPicker(t *testing.T, rows []environment.Item, screen *pickerScreen) (environment.Item, error) {
	t.Helper()
	type result struct {
		item environment.Item
		err  error
	}
	done := make(chan result, 1)
	go func() {
		item, err := choose(screen, i18n.English, func() string { return "" }, rows, "Choose a context", false)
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

func allowTerminalColor(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
}
