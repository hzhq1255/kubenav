package zsh

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestDataErrorsDoNotPrintResults(t *testing.T) {
	failed := errors.New("failed")
	var out bytes.Buffer
	err := Complete(&out, func() ([]model.Entry, error) {
		return []model.Entry{{ID: "partial"}}, failed
	})
	if !errors.Is(err, failed) || out.Len() != 0 {
		t.Fatalf("读取失败仍输出补全：%v %q", err, out.String())
	}
	o := Options{Out: &out, Scope: func() (string, error) { return "", failed }}
	if err := o.Shortcut([]string{"select"}); !errors.Is(err, failed) || out.Len() != 0 {
		t.Fatalf("作用域错误：%v %q", err, out.String())
	}
	if err := (Options{Out: io.Discard}).Shortcut([]string{"help", "extra"}); !errors.Is(err, cli.ErrSyntax) {
		t.Fatalf("帮助参数错误：%v", err)
	}
}

func TestShortcutRejectsBeforeSelection(t *testing.T) {
	if err := (Options{}).Shortcut([]string{"select", "-dev"}); !errors.Is(err, cli.ErrSyntax) {
		t.Fatal(err)
	}
	o := Options{Scope: func() (string, error) { return "session", nil }}
	for _, op := range []string{"select", "unset"} {
		if err := o.Shortcut([]string{op}); err == nil || err.Error() != "exit shell or run before changing KUBECONFIG" {
			t.Fatalf("%s: %v", op, err)
		}
	}
}

func TestShortcutValidatesPathBeforePreparingSnapshot(t *testing.T) {
	target := activation.ViewedTarget("id", "-dev", "digest")
	changed := errors.New("changed")
	for _, tc := range []struct {
		path       string
		prepareErr error
		wantCalls  int
		wantOutput string
	}{
		{"/a:b", nil, 0, ""},
		{"/a\rb", nil, 0, ""},
		{"/a\nb", nil, 0, ""},
		{"/a b", changed, 1, ""},
		{"/a b", nil, 1, "/a b\n"},
	} {
		var out bytes.Buffer
		calls := 0
		o := Options{
			Out:   &out,
			Scope: func() (string, error) { return "global", nil },
			Choose: func(query, title string) (activation.SwitchTarget, error) {
				if query != "-dev" || title != "Current terminal · Choose a context" {
					t.Fatalf("query=%q title=%q", query, title)
				}
				return target, nil
			},
			ConfigPath: func(id string) string {
				if id != target.ID {
					t.Fatal(id)
				}
				return tc.path
			},
			PrepareSwitch: func(got activation.SwitchTarget) (bool, error) {
				calls++
				if got != target || out.Len() != 0 {
					t.Fatal("选择快照丢失或提前输出路径")
				}
				return false, tc.prepareErr
			},
		}
		err := o.Shortcut([]string{"select", "--", "-dev"})
		if calls != tc.wantCalls || out.String() != tc.wantOutput || (err == nil) != (tc.wantOutput != "") || (tc.prepareErr != nil && !errors.Is(err, tc.prepareErr)) {
			t.Fatalf("path=%q calls=%d out=%q err=%v", tc.path, calls, out.String(), err)
		}
	}
}
