package commands

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/spf13/cobra"
)

func TestDispatchHiddenEntrypoints(t *testing.T) {
	var steps []string
	failure := errors.New("hidden command failed")
	d := dispatcher{
		Root: func() *cobra.Command {
			steps = append(steps, "root")
			return newRoot(rootOptions{})
		},
		Shortcut: func(args []string) error {
			steps = append(steps, args...)
			return failure
		},
		Complete: func() error {
			steps = append(steps, "complete")
			return failure
		},
	}
	if err := d.execute([]string{"__kn_env", "set", "--", "a b"}); err != failure || !slices.Equal(steps, []string{"set", "--", "a b"}) {
		t.Fatalf("快捷入口应保留参数并跳过公开注册：%v %v", steps, err)
	}
	steps = nil
	if err := d.execute([]string{"__complete", "extra"}); err != failure || !slices.Equal(steps, []string{"root", "complete"}) {
		t.Fatalf("补全分派错误：%v %v", steps, err)
	}
}

type dispatchScope struct{ err error }

func (s dispatchScope) Scope() (string, error) { return "", s.err }

func TestDispatchPublicCommands(t *testing.T) {
	var out bytes.Buffer
	failure := errors.New("use scope")
	d := dispatcher{Out: &out, Lang: locale.English, Root: func() *cobra.Command {
		return newRoot(rootOptions{Use: use.Options{Runtime: dispatchScope{failure}}})
	}}
	if err := d.execute(nil); err != failure {
		t.Fatalf("裸调用应执行 use：%v", err)
	}
	for _, args := range [][]string{{"us"}, {"help"}, {"use", "--unknown"}} {
		if err := d.execute(args); err != cli.ErrSyntax || out.Len() != 0 {
			t.Fatalf("语法错误 %q：%v %q", args, err, out.String())
		}
	}
	if err := d.execute([]string{"use", "--help"}); err != nil || !bytes.Contains(out.Bytes(), []byte("kubenav use")) {
		t.Fatalf("子命令帮助：%v %q", err, out.String())
	}
}

func TestSkipLanguage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		skip bool
	}{
		{nil, false}, {[]string{"path", "extra"}, true},
		{[]string{"__complete"}, true}, {[]string{"__complete", "extra"}, false},
		{[]string{"current", "--prompt"}, true}, {[]string{"current", "--get-context"}, true},
		{[]string{"current", "--prompt", "extra"}, false}, {[]string{"current", "--get-unknown"}, false},
		{[]string{"__kn_env", "help"}, false},
	} {
		if got := skipLanguage(tc.args); got != tc.skip {
			t.Errorf("%q 跳过语言偏好：%v", tc.args, got)
		}
	}
}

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
			if code := exitCode(&diag, tc.err); code != tc.code || diag.String() != tc.diag {
				t.Fatalf("退出码 %d，诊断 %q；预期 %d，%q", code, diag.String(), tc.code, tc.diag)
			}
		})
	}
}
