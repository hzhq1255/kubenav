package commands

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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
