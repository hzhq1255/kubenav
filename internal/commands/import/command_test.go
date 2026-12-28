package importcmd

import (
	"bytes"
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
}

func (p *refreshPlan) PlanImport(_ importing.ImportDraft, refresh bool) (importing.ImportPlan, []model.Metadata, error) {
	p.refresh = refresh
	return p, nil, nil
}
func (*refreshPlan) Items() []importing.ImportItem {
	return []importing.ImportItem{
		{Action: importing.ImportAdd, Metadata: model.Metadata{Name: "first"}, Context: "b"},
		{Action: importing.ImportSkip, Metadata: model.Metadata{Name: "second"}, Context: "a"},
	}
}
func (*refreshPlan) HasChanges() bool                  { return true }
func (*refreshPlan) EditNew(int, model.Metadata) error { panic("不应编辑") }
func (p *refreshPlan) Commit() (importing.ImportResult, error) {
	p.commits++
	return importing.ImportResult{IDs: []string{"written"}}, nil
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
