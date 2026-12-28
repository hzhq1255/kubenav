package terminal

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/rivo/tview"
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
			const height = 18
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, height)
			view := selectorView{Box: tview.NewBox(), lang: locale.SimplifiedChinese, rows: rows}
			view.SetRect(0, 0, width, height)
			view.filter("")
			draw := func() string {
				screen.Clear()
				view.Draw(screen)
				var text strings.Builder
				for y := range height {
					text.WriteString(pickerText(screen, 0, y, width))
					text.WriteByte('\n')
				}
				return text.String()
			}
			for i, item := range rows {
				view.move(i - view.current)
				list := draw()
				for _, want := range []string{probePickerName + " #1", probePickerName + " #2", probePickerOrigin} {
					if !strings.Contains(list, want) {
						t.Errorf("全屏列表或摘要缺少 %q", want)
					}
				}
				if strings.Contains(list, probePickerPath) {
					t.Errorf("全屏列表或摘要暴露了第 %d 项的合成 API 路径", i+1)
				}
				_, _, style, _ := screen.GetContent(2, 3+i)
				if fg, bg, _ := style.Decompose(); fg != tcell.ColorDefault || bg != tcell.ColorDefault {
					t.Error("NO_COLOR 下列表焦点不应使用自定义颜色")
				}
				view.togglePanel(selectorDetails)
				details := draw()
				for _, want := range []string{probePickerOrigin, item.Context} {
					if !strings.Contains(details, want) {
						t.Errorf("第 %d 项的全屏详情缺少 %q", i+1, want)
					}
				}
				if strings.Contains(details, probePickerPath) {
					t.Errorf("全屏详情暴露了第 %d 项的合成 API 路径", i+1)
				}
				view.togglePanel(selectorDetails)
			}
		})
	}
}
