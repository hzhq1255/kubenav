package importcmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type refreshPlan struct {
	refresh bool
	commits int
	planErr error
	addBoth bool
}

func (p *refreshPlan) PlanImport(_ importing.ImportDraft, refresh bool) (importing.ImportPlan, []model.Metadata, error) {
	p.refresh = refresh
	if p.planErr != nil {
		return nil, nil, p.planErr
	}
	return p, nil, nil
}
func (p *refreshPlan) Items() []importing.ImportItem {
	items := []importing.ImportItem{
		{Action: importing.ImportAdd, Metadata: model.Metadata{Name: "first"}, Context: "b"},
		{Action: importing.ImportSkip, Metadata: model.Metadata{Name: "second"}, Context: "a"},
	}
	if p.addBoth {
		items[1].Action = importing.ImportAdd
	}
	return items
}
func (*refreshPlan) HasChanges() bool                  { return true }
func (*refreshPlan) EditNew(int, model.Metadata) error { panic("不应编辑") }
func (p *refreshPlan) Commit() (importing.ImportResult, error) {
	p.commits++
	return importing.ImportResult{IDs: []string{"written"}}, nil
}

func TestImportCountsCommittedIDsInsteadOfPreviewActions(t *testing.T) {
	// 故意让预览中的两个新增项与 Commit 返回的一个 ID 不同。
	plan := &refreshPlan{addBoth: true}
	var out bytes.Buffer
	cmd := New(Options{
		Planner: plan, Output: output.New(nil, &out, locale.English),
		Collect: func(importing.ImportSource, model.Metadata, []string, bool) (importing.ImportDraft, []importing.ImportProblem, error) {
			return nil, nil, nil
		},
		Confirm: func(string) error {
			if strings.Count(out.String(), "add: ") != 2 || plan.commits != 0 {
				t.Fatalf("确认前预览=%q commits=%d", out.String(), plan.commits)
			}
			return nil
		},
	})
	cmd.SetArgs([]string{"--no-edit", "source"})
	if err := cmd.Execute(); err != nil || plan.commits != 1 ||
		!strings.HasSuffix(out.String(), "Saved 1 entries; 1 not written (see preview).\n") {
		t.Fatalf("err=%v commits=%d output=%q", err, plan.commits, out.String())
	}
}

func TestImportStopsBeforePreview(t *testing.T) {
	failure := errors.New("planning failed")
	closeErr := errors.New("private cleanup failure")
	cancelAndClose := errs.Wrap(errors.Join(closeErr, context.Canceled), "operation cancelled; could not close the source")
	for _, tc := range []struct {
		name                      string
		collectErr, planErr, want error
	}{
		{"cancel", context.Canceled, nil, interaction.ErrCancelled},
		{"open cancelled", errors.Join(context.Canceled, closeErr), nil, interaction.ErrCancelled},
		{"selection cancelled and close failed", cancelAndClose, nil, closeErr},
		{"plan", nil, failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			plan := &refreshPlan{planErr: tc.planErr}
			cmd := New(Options{
				Planner: plan, Output: output.New(nil, &out, locale.English),
				Collect: func(importing.ImportSource, model.Metadata, []string, bool) (importing.ImportDraft, []importing.ImportProblem, error) {
					return nil, nil, tc.collectErr
				},
				Confirm: func(string) error { t.Fatal("失败后不应确认"); return nil },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"--refresh", "--no-edit", "source"})
			err := cmd.Execute()
			if !errors.Is(err, tc.want) || (tc.collectErr != nil && !errors.Is(err, tc.collectErr)) ||
				interaction.Cancelled(err) != (tc.want == interaction.ErrCancelled) ||
				plan.refresh != (tc.collectErr == nil) || out.Len() != 0 || plan.commits != 0 {
				t.Fatalf("err=%v plan=%+v output=%q", err, plan, out.String())
			}
		})
	}
}
