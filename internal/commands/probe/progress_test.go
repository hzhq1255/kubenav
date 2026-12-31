package probe

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type brokenProgress struct {
	layoutTTY
	writes int
	err    error
}

func TestProgressResizesAndClips(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	tty := &layoutTTY{width: 120}
	p := batchProgress{targets: []model.Entry{{Name: "华东\x1b\n" + strings.Repeat("测试", 60)}}, msg: output.New(tty, tty, i18n.SimplifiedChinese).Message()}
	for _, width := range []int{120, 60, 20, 8, 6, 0} {
		tty.width = width
		if got := p.msg.ProgressWidth(); got != width {
			t.Fatalf("宽度 %d != %d", got, width)
		}
		if width == 0 {
			continue
		}
		line := p.line(width - 1)
		if width == 8 && line != "0/1 ^C" {
			t.Errorf("极窄进度缺少中断提示：%q", line)
		}
		if render.Width(line) >= width || strings.ContainsAny(line, "\x1b\n") || !strings.HasPrefix(line, "0/1") || (width >= 60 && !strings.Contains(line, "Ctrl-C 中断")) {
			t.Errorf("%d: %q", width, line)
		}
	}
}

func (w *brokenProgress) Write(p []byte) (int, error) {
	w.writes++
	return len(p) - 1, w.err
}

func TestBatchProgress(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERM", "xterm-256color")
	for _, tc := range []string{"tty", "stdout", "stderr", "json", "yaml", "dumb", "plain", "short", "error"} {
		t.Run(tc, func(t *testing.T) {
			var out, diag layoutTTY
			out.width, diag.width = 80, 60
			var stdout, stderr io.Writer = &out, &diag
			var pipe bytes.Buffer
			broken := &brokenProgress{}
			broken.width = 80
			args := []string{"--all", "--timeout", "1m"}
			switch tc {
			case "stdout":
				stdout = &pipe
			case "stderr":
				stderr = &pipe
			case "json", "yaml":
				args = append(args, "-o", tc)
			case "plain":
				t.Setenv("NO_COLOR", "")
			case "dumb":
				t.Setenv("TERM", "dumb")
			case "short", "error":
				stderr = broken
				if tc == "error" {
					broken.err = io.ErrClosedPipe
				}
			}
			targets := &countedTargets{}
			cmd := New(Options{Directory: targets, Observation: targets, Output: output.New(stdout, stderr, i18n.English)})
			cmd.SetArgs(args)
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			if err := cmd.Execute(); err == nil || targets.observations != 3 || targets.queries != 1 {
				t.Fatalf("err=%v counts=%+v", err, targets)
			}
			if strings.Contains(out.String()+pipe.String(), "Ctrl-C") {
				t.Fatal("进度进入结果或管道")
			}
			got := diag.String()
			switch tc {
			case "tty":
				for _, want := range []string{"0/3", "broken", "1/3", "success", "2/3", "available", "Ctrl-C"} {
					if !strings.Contains(got, want) {
						t.Fatalf("%q 缺少 %q", got, want)
					}
				}
				if strings.Contains(got, "private") || strings.Count(out.String(), "Probe results") != 1 {
					t.Fatalf("结果重复或泄露 %q %q", got, out.String())
				}
			case "short", "error":
				if broken.writes != 1 || !strings.Contains(out.String(), "available") {
					t.Errorf("进度写入 %d 次，结果 %q", broken.writes, out.String())
				}
			default:
				if got != "" {
					t.Errorf("意外进度 %q", got)
				}
			}
		})
	}
}
