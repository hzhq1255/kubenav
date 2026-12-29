package view_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

func TestColorEnabled(t *testing.T) {
	clitest.AllowColor(t)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	tty := &clitest.TTY{}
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
		{name: "TUI 表格", out: clitest.Output{Writer: tty, Width: 80}},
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
