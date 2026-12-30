package rm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestRemovalReferenceOrder(t *testing.T) {
	preview := activation.RemovalPreview{Copies: 1, References: []activation.Reference{
		{Path: "/known"}, {Path: "/unknown", Err: errors.New("private-detail")},
	}}
	var out bytes.Buffer
	writePreview(view.UI{Out: &out, Lang: locale.English, Width: 120}, preview, true)
	if strings.Contains(out.String(), "private-detail") {
		t.Fatal("引用检查错误泄露")
	}
	rest := out.String()
	for _, text := range []string{"Global default: not referenced", "Active sessions", "Referenced by this session's KUBECONFIG", "/known", "Could not check KUBECONFIG path", "/unknown", "Other shells"} {
		_, after, ok := strings.Cut(rest, text)
		if !ok {
			t.Fatalf("预览顺序错误，缺少 %q：%s", text, out.String())
		}
		rest = after
	}
}

type blockedPlanner struct {
	id, env string
	err     error
}

func (p *blockedPlanner) PlanRemoval(id, env string) (activation.RemovalPlan, error) {
	p.id, p.env = id, env
	return blockedPlan{}, p.err
}

func TestBlockedRemovalStillPreviewsWithoutConfirming(t *testing.T) {
	t.Setenv("KUBECONFIG", "first:second")
	blocked := errors.New("blocked")
	planner := &blockedPlanner{err: blocked}
	var preview, result bytes.Buffer
	cmd := New(Options{
		Choose: func(string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected"}}, nil
		},
		Planner: planner,
		Output:  output.New(&result, &preview, locale.English),
		Confirm: func(string) error { t.Fatal("阻断时不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	want := "Delete entry\n  Name: demo\n  ID: selected\n  Config file: /managed/demo\n  API Server: https://api.invalid\n"
	if err := cmd.Execute(); err != blocked || preview.String() != want || result.Len() != 0 {
		t.Fatalf("preview=%q err=%v", preview.String(), err)
	}
	if planner.id != "selected" || planner.env != "first:second" {
		t.Fatalf("id=%q env=%q", planner.id, planner.env)
	}
}
