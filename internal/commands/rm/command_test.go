package rm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type blockedPlan struct{}

func (blockedPlan) Preview() activation.RemovalPreview {
	return activation.RemovalPreview{Entry: model.Entry{ID: "selected", Name: "demo"}, Server: "https://api.invalid", Path: "/managed/demo", Copies: 1}
}
func (blockedPlan) Commit() error { panic("阻断时不应删除") }

type failedRemoval struct {
	blockedPlan
	err     error
	commits int
}

func (p *failedRemoval) PlanRemoval(string, string) (activation.RemovalPlan, error) { return p, nil }
func (p *failedRemoval) Commit() error {
	p.commits++
	return p.err
}

func TestRemovalCommitFailureDoesNotReportSuccess(t *testing.T) {
	plan := &failedRemoval{err: errors.New("references changed")}
	confirmed := false
	var preview, result bytes.Buffer
	cmd := New(Options{
		Planner: plan,
		Choose: func(string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected"}}, nil
		},
		Out: &result, ErrOut: &preview, Lang: locale.English,
		Confirm: func(string) error { confirmed = true; return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != plan.err || !confirmed || plan.commits != 1 || result.Len() != 0 ||
		!strings.Contains(preview.String(), "Active sessions will keep using their copies after deletion.") {
		t.Fatalf("err=%v confirmed=%v commits=%d", err, confirmed, plan.commits)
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
		Out:     &result, ErrOut: &preview, Lang: locale.English,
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
