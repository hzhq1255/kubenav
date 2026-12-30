package rm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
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
		Output:  output.New(&result, &preview, locale.English),
		Confirm: func(string) error { confirmed = true; return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != plan.err || !confirmed || plan.commits != 1 || result.Len() != 0 ||
		!strings.Contains(preview.String(), "Active sessions will keep using their copies after deletion.") {
		t.Fatalf("err=%v confirmed=%v commits=%d", err, confirmed, plan.commits)
	}
}
