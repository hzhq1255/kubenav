package rm

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type blockedPlan struct{}

func (blockedPlan) Preview() activation.RemovalPreview {
	return activation.RemovalPreview{Entry: model.Entry{ID: "selected"}}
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
	cmd := New(Options{
		Planner: plan,
		Choose: func(string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected"}}, nil
		},
		Preview: func(activation.RemovalPreview, bool) error { return nil },
		Confirm: func(string) error { confirmed = true; return nil },
		Deleted: func(string) { t.Fatal("删除提交失败后不应报告成功") },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != plan.err || !confirmed || plan.commits != 1 {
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
	previewed := false
	cmd := New(Options{
		Choose: func(string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected"}}, nil
		},
		Planner: planner,
		Preview: func(p activation.RemovalPreview, references bool) error {
			if references || p.Entry.ID != "selected" {
				t.Fatal("阻断预览不应显示可删除的引用结论")
			}
			previewed = true
			return nil
		},
		Confirm: func(string) error { t.Fatal("阻断时不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != blocked || !previewed {
		t.Fatalf("previewed=%v err=%v", previewed, err)
	}
	if planner.id != "selected" || planner.env != "first:second" {
		t.Fatalf("id=%q env=%q", planner.id, planner.env)
	}
}
