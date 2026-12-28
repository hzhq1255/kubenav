package terminal

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

const (
	probePickerName   = "共享集群"
	probePickerOrigin = "https://api.invalid:6443"
	probePickerPath   = "/fake-"
)

func seedProbePicker(t *testing.T) sandbox {
	t.Helper()
	env := isolate(t)
	for i, context := range []string{"西区", "东区"} {
		source := filepath.Join(env.home, context+".yaml")
		server := probePickerOrigin + probePickerPath + fmt.Sprint(i+1)
		data := strings.ReplaceAll(config(server, "test-token"), "shared", context)
		put(t, source, data)
		invoke(t, "y\n", "import", "--no-edit", "--name", probePickerName, source)
	}
	put(t, env.settingsPath, `{"language":"zh-CN"}`)
	return env
}

func TestProbePickerOriginInNumberedStderr(t *testing.T) {
	seedProbePicker(t)
	allowTerminalColor(t)
	for _, width := range []int{0, 60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			output := tableOutput{Writer: &stderr, width: width}
			if width != 0 {
				t.Setenv("NO_COLOR", "")
			}
			if status := Execute([]string{"probe", probePickerName}, strings.NewReader("q\n"), &stdout, output); status != 2 {
				t.Fatalf("两个同名条目应进入编号选择器并可取消，退出码：%d", status)
			}
			if stdout.Len() != 0 || strings.ContainsRune(stderr.String(), '\x1b') {
				t.Fatal("编号菜单只应向 stderr 输出纯文本")
			}
			if strings.Contains(stderr.String(), probePickerPath) {
				t.Error("编号菜单暴露了合成 API 路径")
			}
			for _, want := range []string{"1. " + probePickerName, "2. " + probePickerName, "西区", "东区"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("编号菜单缺少消歧文本 %q", want)
				}
			}
			if strings.Count(stderr.String(), probePickerOrigin) != 2 {
				t.Error("编号菜单应保留两个条目的 API origin")
			}
			for _, line := range strings.Split(stderr.String(), "\n") {
				if render.Width(line) > view.WidthOrDefault(width) {
					t.Error("编号菜单超出终端字格预算")
				}
			}
		})
	}
}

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
	env := seedProbePicker(t)
	rows, err := newApp(env.home, env.store).directory.Catalog()
	if err != nil || len(rows) != 2 {
		t.Fatalf("无法读取两个合成条目：%v", err)
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := &originScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: width}
			_, err := selector.Choose(screen, locale.SimplifiedChinese, func() string { return "" }, rows, "Choose a context")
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
