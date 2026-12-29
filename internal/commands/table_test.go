package commands

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type tableOutput struct {
	io.Writer
	width int
}

func (w tableOutput) TerminalWidth() int { return w.width }

type fakeTTY struct{ bytes.Buffer }

func (*fakeTTY) CLIColorEnabled() bool { return true }

func allowTerminalColor(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
}

func TestColorEnabled(t *testing.T) {
	allowTerminalColor(t)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	tty := &fakeTTY{}
	for _, tt := range []struct {
		name   string
		out    io.Writer
		key    string
		value  string
		enable bool
	}{
		{name: "终端", out: tty, enable: true},
		{name: "重定向", out: write},
		{name: "缓冲区", out: &bytes.Buffer{}},
		{name: "TUI 表格", out: tableOutput{Writer: tty, width: 80}},
		{name: "NO_COLOR", out: tty, key: "NO_COLOR", value: "1"},
		{name: "NO_COLOR 为空", out: tty, key: "NO_COLOR"},
		{name: "TERM=dumb", out: tty, key: "TERM", value: "dumb"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.key != "" {
				t.Setenv(tt.key, tt.value)
			}
			if got := view.New(tt.out, locale.English).ANSI; got != tt.enable {
				t.Errorf("colorEnabled = %t, want %t", got, tt.enable)
			}
		})
	}
}

func TestCatalogListMarksGlobalDefaultNotSession(t *testing.T) {
	env := isolate(t)
	for _, fixture := range []struct{ name, server string }{
		{"生产", "https://prod.example.invalid"},
		{"staging", "https://staging.example.invalid"},
	} {
		source := filepath.Join(env.home, fixture.name+".yaml")
		put(t, source, config(fixture.server, "test-only"))
		invoke(t, "y\n", "import", "--no-edit", "--name", fixture.name, source)
	}
	invoke(t, "", "use", "生产")
	session := strings.TrimSpace(invoke(t, "", "path", "staging"))
	t.Setenv("KUBECONFIG", session)

	for _, tt := range []struct{ locale, legend string }{{"en", "* = global default"}, {"zh-CN", "* 表示全局默认"}} {
		t.Run(tt.locale, func(t *testing.T) {
			put(t, env.settingsPath, `{"language":"`+tt.locale+`"}`)
			out := invoke(t, "", "ls")
			if !strings.Contains(out, "\n* 生产") || !strings.Contains(out, "\n  staging") ||
				!strings.Contains(out, "\n"+tt.legend+"\n") || strings.Count(out, "* ") != 2 {
				t.Fatalf("只应标记全局默认而非当前会话，并说明标记含义：\n%s", out)
			}
			if filtered := invoke(t, "", "ls", "staging"); !strings.Contains(filtered, "staging") || strings.Contains(filtered, "*") {
				t.Errorf("全局默认不在筛选结果中时不应标记其他行：\n%s", filtered)
			}
		})
	}

	for _, item := range entries(t, env.store) {
		if out := invoke(t, "", "show", item.ID); !strings.Contains(out, item.ID) ||
			!strings.Contains(out, "shared") || !strings.Contains(out, "operator") {
			t.Errorf("show 应保留 ID、上下文和用户引用：\n%s", out)
		}
	}
}
