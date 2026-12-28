package importcmd

import (
	"errors"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

type refreshPlan struct {
	refresh bool
	commits int
}

func (p *refreshPlan) PlanImport(_ importing.ImportDraft, refresh bool) (importing.ImportPlan, []model.Metadata, error) {
	p.refresh = refresh
	return p, nil, nil
}
func (*refreshPlan) Items() []importing.ImportItem     { return make([]importing.ImportItem, 2) }
func (*refreshPlan) HasChanges() bool                  { return true }
func (*refreshPlan) EditNew(int, model.Metadata) error { panic("不应编辑") }
func (p *refreshPlan) Commit() (importing.ImportResult, error) {
	p.commits++
	return importing.ImportResult{IDs: []string{"written"}}, nil
}

func TestNoEditStillRequiresCompletePreviewAndConfirmation(t *testing.T) {
	for _, stage := range []string{"preview", "cancel", "success"} {
		t.Run(stage, func(t *testing.T) {
			p := &refreshPlan{}
			var previewed, confirmed bool
			var note string
			cmd := New(Options{
				Planner: p,
				Collect: func(s importing.ImportSource, _ model.Metadata, names []string, all bool) (importing.ImportDraft, []importing.ImportProblem, error) {
					if s.Kind != importing.SSHHost || s.Locator != "demo" || s.Path != "remote file" || all || !slices.Equal(names, []string{"b", "a"}) {
						t.Fatal("来源或上下文顺序错误")
					}
					return nil, []importing.ImportProblem{{}}, nil
				},
				Preview: func(_ importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) error {
					previewed = len(items) == 2 && len(problems) == 1
					if stage == "preview" {
						return errors.New("private output failure")
					}
					return nil
				},
				Confirm: func(string) error {
					if !previewed || p.commits != 0 {
						t.Fatal("确认顺序错误")
					}
					confirmed = true
					if stage == "cancel" {
						return interaction.ErrCancelled
					}
					return nil
				},
				Note: func(text string, role presentation.Role) error {
					if role != presentation.Warning || p.commits != 1 {
						t.Fatal("应在提交后提示跳过项")
					}
					note = text
					return nil
				},
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"--ssh", "demo", "--remote-path", "remote file", "--context", "b", "--context", "a", "--refresh", "--no-edit"})
			err := cmd.Execute()
			if !p.refresh || !previewed || confirmed != (stage != "preview") {
				t.Fatalf("refresh=%v previewed=%v confirmed=%v err=%v", p.refresh, previewed, confirmed, err)
			}
			if stage == "success" {
				if err != nil || p.commits != 1 || note != "Saved 1 entries; 2 not written (see preview)." {
					t.Fatalf("commits=%d note=%q err=%v", p.commits, note, err)
				}
			} else if p.commits != 0 || note != "" || err == nil ||
				(stage == "cancel" && err != interaction.ErrCancelled) ||
				(stage == "preview" && err.Error() != "cannot display import preview") {
				t.Fatalf("commits=%d note=%q err=%v", p.commits, note, err)
			}
		})
	}
}
