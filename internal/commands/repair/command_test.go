package repair

import (
	"context"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type repairFixture struct {
	id, path string
	commits  int
}

func (p *repairFixture) PlanRepair(_ context.Context, id, path string) (importing.RepairPlan, error) {
	p.id, p.path = id, path
	return p, nil
}

func (p *repairFixture) Preview() importing.RepairPreview {
	return importing.RepairPreview{ID: p.id, Name: "original"}
}

func (p *repairFixture) Commit() error { p.commits++; return nil }

func TestRepairConfirmationAndResult(t *testing.T) {
	for _, tc := range []struct {
		name    string
		confirm error
	}{
		{"cancel", interaction.ErrCancelled},
		{"read-error", errors.New("private input error")},
		{"success", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := &repairFixture{}
			var saved string
			previewed := false
			cmd := New(Options{
				Repairer: plan,
				Preview: func(p importing.RepairPreview) error {
					previewed = p.ID == "full-id"
					return nil
				},
				Confirm: func(string) error {
					if !previewed || plan.commits != 0 {
						t.Fatal("修复必须在预览后询问，确认前不能提交")
					}
					return tc.confirm
				},
				Repaired: func(name string) error { saved = name; return nil },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"full-id", "--from", "candidate file "})
			err := cmd.Execute()
			if plan.path != "candidate file " || !previewed {
				t.Fatalf("path=%q previewed=%v", plan.path, previewed)
			}
			if tc.confirm == nil {
				if err != nil || plan.commits != 1 || saved != "original" {
					t.Fatalf("err=%v commits=%d saved=%q", err, plan.commits, saved)
				}
				return
			}
			if plan.commits != 0 || saved != "" || err == nil {
				t.Fatalf("commits=%d saved=%q err=%v", plan.commits, saved, err)
			}
			if tc.confirm == interaction.ErrCancelled {
				if err != tc.confirm {
					t.Fatal("取消错误身份丢失")
				}
			} else if err.Error() != "cannot complete repair confirmation" {
				t.Fatal("确认错误未脱敏")
			}
		})
	}
}
