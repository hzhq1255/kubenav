package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/process"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
	"github.com/spf13/cobra"
)

func TestCLISafeDiagnostics(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
		for _, tc := range commandtest.DiagnosticCases(t.Context()) {
			var diag bytes.Buffer
			if code := exitCode(&diag, lang, tc.Err); code != 1 || diag.String() != "kubenav: "+lang.Text(tc.Want)+"\n" {
				t.Fatalf("诊断不符：%d %q", code, diag.String())
			}
		}
	}
}

func TestProbeDiagnosticLines(t *testing.T) {
	err := errs.Join(
		errs.Target("one\n\x1b[31m", errs.New("cannot probe this target")),
		errs.Target("two", errs.Newf("probe failed: %s", interaction.MessageKey("timeout"))),
		errs.Target("three", errs.New("could not save probe history")),
	)
	var out bytes.Buffer
	want := "kubenav: one��[31m: 无法探测该目标。\nkubenav: two: 探测失败：超时\nkubenav: three: 无法保存探测历史。\n"
	if code := exitCode(&out, i18n.SimplifiedChinese, err); code != 1 || out.String() != want {
		t.Fatalf("逐项诊断未保留顺序或安全转义：%d %q", code, out.String())
	}
}

type failedDiagnostics struct{ calls int }

func (w *failedDiagnostics) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("synthetic-private")
}

func TestDiagnosticWriteFailurePreservesStatus(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{errs.Join(errs.New("first"), errs.New("second")), 1},
		{interaction.ErrCancelled, 2},
	} {
		var w failedDiagnostics
		if code := exitCode(&w, i18n.English, tc.err); code != tc.code || w.calls != 1 {
			t.Fatalf("退出码 %d，写入次数 %d", code, w.calls)
		}
	}
}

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
	d := dispatcher{Out: &out, Lang: i18n.English, Root: func() *cobra.Command {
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
		{"取消", fmt.Errorf("private: %w", interaction.ErrCancelled), 2, "kubenav: cancelled\n"},
		{"打开取消且清理失败", interaction.CancellationError(errors.Join(context.Canceled, errors.New("private cleanup"))), 2, "kubenav: cancelled\n"},
		{"恢复失败且建连取消", interaction.CancellationError(errors.Join(errors.New("private restore"), context.Canceled)), 1, "kubenav: operation failed\n"},
		{"同文案普通错误", errors.New("cancelled"), 1, "kubenav: operation failed\n"},
		{"探测诊断", errs.Join(errs.New("first"), errs.New("second")), 1, "kubenav: first\nkubenav: second\n"},
		{"次要退出状态", errors.Join(errors.New("private"), process.Status(23)), 1, "kubenav: operation failed\n"},
		{"取消且关闭失败", errs.Wrap(errors.Join(errors.New("private"), interaction.ErrCancelled), "operation cancelled; could not close the source"), 1, "kubenav: operation cancelled; could not close the source\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diag bytes.Buffer
			if code := exitCode(&diag, i18n.English, tc.err); code != tc.code || diag.String() != tc.diag {
				t.Fatalf("退出码 %d，诊断 %q；预期 %d，%q", code, diag.String(), tc.code, tc.diag)
			}
		})
	}
}
