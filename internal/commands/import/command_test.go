package importcmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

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
		Planner: plan, ErrOut: &out, Lang: locale.English,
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
	for _, tc := range []struct {
		name                      string
		collectErr, planErr, want error
	}{
		{"cancel", context.Canceled, nil, interaction.ErrCancelled},
		{"plan", nil, failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			plan := &refreshPlan{planErr: tc.planErr}
			cmd := New(Options{
				Planner: plan, ErrOut: &out, Lang: locale.English,
				Collect: func(importing.ImportSource, model.Metadata, []string, bool) (importing.ImportDraft, []importing.ImportProblem, error) {
					return nil, nil, tc.collectErr
				},
				Confirm: func(string) error { t.Fatal("失败后不应确认"); return nil },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"--refresh", "--no-edit", "source"})
			if err := cmd.Execute(); err != tc.want || plan.refresh != (tc.collectErr == nil) || out.Len() != 0 || plan.commits != 0 {
				t.Fatalf("err=%v plan=%+v output=%q", err, plan, out.String())
			}
		})
	}
}

type importOutput struct {
	text        bytes.Buffer
	plan        *refreshPlan
	fail        bool
	earlyResult bool
}

func (*importOutput) CLIColorEnabled() bool { return true }

func (w *importOutput) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("Saved ")) && w.plan.commits != 1 {
		w.earlyResult = true
	}
	n, err := w.text.Write(p)
	if w.fail && bytes.Contains(p, []byte("invalid config")) {
		return n, errors.New("private output failure")
	}
	return n, err
}

func TestNoEditStillRequiresCompletePreviewAndConfirmation(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"preview", "cancel", "success"} {
		t.Run(stage, func(t *testing.T) {
			p := &refreshPlan{}
			out := &importOutput{plan: p, fail: stage == "preview"}
			confirmed := false
			previewed := func() bool {
				text := out.text.String()
				return strings.Count(text, "first") == 1 && strings.Count(text, "second") == 1 &&
					strings.Count(text, "/broken") == 1 && strings.Contains(text, "invalid config")
			}
			cmd := New(Options{
				Planner: p, ErrOut: out, Lang: locale.English,
				Collect: func(s importing.ImportSource, _ model.Metadata, names []string, all bool) (importing.ImportDraft, []importing.ImportProblem, error) {
					if s.Kind != importing.SSHHost || s.Locator != "demo" || s.Path != "remote file" || all || !slices.Equal(names, []string{"b", "a"}) {
						t.Fatal("来源或上下文顺序错误")
					}
					return nil, []importing.ImportProblem{{Source: "/broken", Err: errors.New("invalid config")}}, nil
				},
				Confirm: func(string) error {
					if !previewed() || p.commits != 0 {
						t.Fatal("确认顺序错误")
					}
					confirmed = true
					if stage == "cancel" {
						return interaction.ErrCancelled
					}
					return nil
				},
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"--ssh", "demo", "--remote-path", "remote file", "--context", "b", "--context", "a", "--refresh", "--no-edit"})
			err := cmd.Execute()
			if !p.refresh || !previewed() || confirmed != (stage != "preview") || out.earlyResult {
				t.Fatalf("refresh=%v output=%q confirmed=%v err=%v", p.refresh, out.text.String(), confirmed, err)
			}
			note := out.text.String()
			if stage == "success" {
				if err != nil || p.commits != 1 || strings.Count(note, "Saved ") != 1 ||
					!strings.HasSuffix(note, "\x1b[33mSaved 1 entries; 2 not written (see preview).\x1b[0m\n") {
					t.Fatalf("commits=%d note=%q err=%v", p.commits, note, err)
				}
			} else if p.commits != 0 || strings.Contains(note, "Saved ") || err == nil ||
				(stage == "cancel" && err != interaction.ErrCancelled) ||
				(stage == "preview" && err.Error() != "cannot display import preview") {
				t.Fatalf("commits=%d note=%q err=%v", p.commits, note, err)
			}
		})
	}
}
