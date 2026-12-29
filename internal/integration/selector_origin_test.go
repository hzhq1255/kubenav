package integration_test

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

const (
	probePickerName   = "共享集群"
	probePickerOrigin = "https://api.invalid:6443"
	probePickerPath   = "/fake-"
)

func seedProbePicker(t *testing.T) commandtest.Sandbox {
	t.Helper()
	env := commandtest.Isolate(t)
	for i, context := range []string{"西区", "东区"} {
		source := filepath.Join(env.Home, context+".yaml")
		server := probePickerOrigin + probePickerPath + fmt.Sprint(i+1)
		data := strings.ReplaceAll(commandtest.Config(server, "test-token"), "shared", context)
		clitest.Put(t, source, data)
		invoke(t, "y\n", "import", "--no-edit", "--name", probePickerName, source)
	}
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	return env
}

func TestProbePickerOriginInNumberedStderr(t *testing.T) {
	seedProbePicker(t)
	clitest.AllowColor(t)
	for _, width := range []int{0, 60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			output := clitest.Output{Writer: &stderr, Width: width}
			if width != 0 {
				t.Setenv("NO_COLOR", "")
			}
			if status := commands.Execute([]string{"probe", probePickerName}, strings.NewReader("q\n"), &stdout, output); status != 2 {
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
			budget := width
			if budget == 0 {
				budget = 80
			}
			for _, line := range strings.Split(stderr.String(), "\n") {
				if render.Width(line) > budget {
					t.Error("编号菜单超出终端字格预算")
				}
			}
		})
	}
}
