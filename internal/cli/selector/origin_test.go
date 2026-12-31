package selector_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

const (
	probePickerName   = "共享集群"
	probePickerOrigin = "https://api.invalid:6443"
	probePickerPath   = "/fake-"
)

type originScreen struct {
	tcell.SimulationScreen
	width  int
	frames []string
	focus  []tcell.Style
}

func (s *originScreen) Init() error {
	if err := s.SimulationScreen.Init(); err != nil {
		return err
	}
	s.SetSize(s.width, 18)
	return nil
}

func (s *originScreen) Show() {
	s.SimulationScreen.Show()
	keys := [...]tcell.Key{tcell.KeyTab, tcell.KeyTab, tcell.KeyDown, tcell.KeyTab, tcell.KeyEscape}
	i := len(s.frames)
	if i >= len(keys) {
		return
	}
	var text strings.Builder
	for y := range 18 {
		for x := 0; x < s.width; {
			r, combining, _, cells := s.GetContent(x, y)
			text.WriteRune(r)
			text.WriteString(string(combining))
			x += max(1, cells)
		}
		text.WriteByte('\n')
	}
	s.frames = append(s.frames, text.String())
	if i == 0 || i == 3 {
		_, _, style, _ := s.GetContent(2, 3+len(s.focus))
		s.focus = append(s.focus, style)
	}
	_ = s.PostEvent(tcell.NewEventKey(keys[i], 0, tcell.ModNone))
}

func TestProbePickerOriginOnScreen(t *testing.T) {
	services := isolatedLibrary(t)
	for i, context := range []string{"西区", "东区"} {
		importContext(t, probePickerName, context, probePickerOrigin+probePickerPath+fmt.Sprint(i+1))
	}
	rows, err := services.Directory.Catalog()
	if err != nil || len(rows) != 2 {
		t.Fatalf("无法读取两个合成条目：%v", err)
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := &originScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: width}
			_, err := selector.ChooseForTest(screen, i18n.SimplifiedChinese, func() string { return "" }, rows, "Choose a context", false)
			if !errors.Is(err, interaction.ErrCancelled) || len(screen.frames) != 5 {
				t.Fatalf("取消选择：%v，画面数：%d", err, len(screen.frames))
			}
			for i, item := range rows {
				list := screen.frames[3*i]
				for _, want := range []string{probePickerName + " #1", probePickerName + " #2", probePickerOrigin} {
					if !strings.Contains(list, want) {
						t.Errorf("全屏列表或摘要缺少 %q", want)
					}
				}
				if strings.Contains(list, probePickerPath) {
					t.Errorf("全屏列表或摘要暴露了第 %d 项的合成 API 路径", i+1)
				}
				style := screen.focus[i]
				if fg, bg, _ := style.Decompose(); fg != tcell.ColorDefault || bg != tcell.ColorDefault {
					t.Error("NO_COLOR 下列表焦点不应使用自定义颜色")
				}
				details := screen.frames[3*i+1]
				for _, want := range []string{probePickerOrigin, item.Context} {
					if !strings.Contains(details, want) {
						t.Errorf("第 %d 项的全屏详情缺少 %q", i+1, want)
					}
				}
				if strings.Contains(details, probePickerPath) {
					t.Errorf("全屏详情暴露了第 %d 项的合成 API 路径", i+1)
				}
			}
		})
	}
}
