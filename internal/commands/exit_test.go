package commands

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/process"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestExitCodePreservesErrorIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
		diag string
	}{
		{"成功", nil, 0, ""},
		{"子进程退出", fmt.Errorf("run: %w", process.Status(23)), 23, ""},
		{"子进程信号", process.Status(143), 143, ""},
		{"子进程退出码与取消相同", process.Status(2), 2, ""},
		{"取消", fmt.Errorf("import: %w", interaction.ErrCancelled), 2, "kubenav: import: cancelled\n"},
		{"同文案普通错误", errors.New("cancelled"), 1, "kubenav: cancelled\n"},
		{"探测诊断", fmt.Errorf("probe: %w", probecmd.Diagnostics{"first", "第二条"}), 1, "kubenav: first\nkubenav: 第二条\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diag bytes.Buffer
			if code := ExitCode(&diag, tc.err); code != tc.code || diag.String() != tc.diag {
				t.Fatalf("退出码 %d，诊断 %q；预期 %d，%q", code, diag.String(), tc.code, tc.diag)
			}
		})
	}
}
