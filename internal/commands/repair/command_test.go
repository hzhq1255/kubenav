package repair

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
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
			var saved, preview bytes.Buffer
			previewed := false
			cmd := New(Options{
				Repairer: plan,
				Output:   output.New(&saved, &preview, i18n.English),
				Confirm: func(question string) error {
					previewed = strings.Contains(preview.String(), "  ID: full-id\n") &&
						strings.HasSuffix(preview.String(), "The rescue copy contains unencrypted credentials and is not a library backup.\n")
					if !previewed || question != "Replace the damaged config?" || plan.commits != 0 || saved.Len() != 0 {
						t.Fatal("修复必须在预览后询问，确认前不能提交")
					}
					return tc.confirm
				},
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"full-id", "--from", "candidate file "})
			err := cmd.Execute()
			if plan.path != "candidate file " || plan.id != "full-id" || !previewed {
				t.Fatalf("path=%q previewed=%v", plan.path, previewed)
			}
			if tc.confirm == nil {
				if err != nil || plan.commits != 1 || saved.String() != "Repaired entry: original\n" {
					t.Fatalf("err=%v commits=%d saved=%q", err, plan.commits, saved.String())
				}
				return
			}
			if plan.commits != 0 || saved.Len() != 0 || err == nil {
				t.Fatalf("commits=%d saved=%q err=%v", plan.commits, saved.String(), err)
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

type brokenOutput struct{ err error }

func (w brokenOutput) Write(p []byte) (int, error) { return len(p) - 1, w.err }

func TestRepairWriteFailures(t *testing.T) {
	for _, stage := range []string{"preview", "result"} {
		t.Run(stage, func(t *testing.T) {
			plan := &repairFixture{}
			var preview, result bytes.Buffer
			failure := errors.New("result write failed")
			confirms := 0
			o := Options{Repairer: plan, Output: output.New(&result, &preview, i18n.English),
				Confirm: func(string) error { confirms++; return nil }}
			if stage == "preview" {
				o.Output = output.New(&result, brokenOutput{}, o.Lang)
			} else {
				o.Output = output.New(brokenOutput{err: failure}, &preview, o.Lang)
			}
			cmd := New(o)
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"full-id", "--from", "candidate"})
			err := cmd.Execute()
			if stage == "preview" {
				if err == nil || err.Error() != "cannot display repair preview" || confirms != 0 || plan.commits != 0 || result.Len() != 0 {
					t.Fatalf("err=%v confirms=%d commits=%d result=%q", err, confirms, plan.commits, result.String())
				}
			} else if !errors.Is(err, failure) || err.Error() != "entry repaired, but could not display the result" || confirms != 1 || plan.commits != 1 {
				t.Fatalf("err=%v confirms=%d commits=%d", err, confirms, plan.commits)
			}
		})
	}
}
