package repair

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

type repairerFunc func(context.Context, string, string) (importing.RepairPlan, error)

func (f repairerFunc) PlanRepair(ctx context.Context, id, path string) (importing.RepairPlan, error) {
	return f(ctx, id, path)
}

type terminalRepairPlan struct {
	preview importing.RepairPreview
	commit  func() error
}

func (p terminalRepairPlan) Preview() importing.RepairPreview { return p.preview }

func (p terminalRepairPlan) Commit() error { return p.commit() }

func TestRepairPreviewTerminalWidths(t *testing.T) {
	clitest.AllowColor(t)
	preview := importing.RepairPreview{Name: commandtest.RepairName, ID: strings.Repeat("abcdef", 15), Context: "原上下文",
		Server: "https://example.invalid:6443", Fault: importing.RepairInvalidReferences,
		BackupPath: "/" + strings.Repeat("研发e\u0301", 20) + "/original.yaml", AffectsShared: true, ClearsProbe: true}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				draw := func() string {
					diag := &clitest.Screen{Width: width}
					c := console.Console{Lang: lang, Out: diag, In: bufio.NewReader(strings.NewReader(""))}
					cmd := New(Options{Output: output.New(io.Discard, diag, lang), Confirm: c.Confirm,
						Repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
							return terminalRepairPlan{preview: preview, commit: func() error { t.Fatal("empty input committed"); return nil }}, nil
						})})
					cmd.SetArgs([]string{preview.ID, "--from", "candidate.yaml"})
					cmd.SilenceUsage, cmd.SilenceErrors = true, true
					if err := cmd.Execute(); !errors.Is(err, interaction.ErrCancelled) {
						t.Fatal(err)
					}
					return diag.String()
				}
				styled := draw()
				plain := clitest.Plain(styled)
				if styled == plain {
					t.Fatal("expected existing semantic styles")
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width {
						t.Errorf("line exceeds %d columns: %q", width, line)
					}
				}
				for _, want := range []string{preview.Name, preview.ID, preview.BackupPath, preview.Context, lang.Text("Invalid kubeconfig references"),
					lang.Text("Namespace") + lang.Text(":") + "—", lang.Text(interaction.RepairRescueWarning)} {
					if !strings.Contains(clitest.WithoutWhitespace(plain), clitest.WithoutWhitespace(want)) {
						t.Errorf("preview lost %q:\n%s", want, plain)
					}
				}
				t.Setenv("NO_COLOR", "")
				if got := draw(); got != plain {
					t.Fatalf("NO_COLOR changed preview text:\n%s", got)
				}
			})
		}
	}
	t.Setenv("TERM", "dumb")
	var buf bytes.Buffer
	u := view.New(&buf, locale.English)
	u.Fields(presentation.Indent, interaction.RepairFields(locale.English, preview)...)
	if !strings.Contains(buf.String(), "Namespace: -") || !strings.Contains(buf.String(), preview.BackupPath) {
		t.Error("dumb/non-TTY output did not preserve the placeholder and full path")
	}
}

func TestRepairErrorsAreRedacted(t *testing.T) {
	for _, stage := range []string{"preview", "commit"} {
		t.Run(stage, func(t *testing.T) {
			var diag bytes.Buffer
			secretErr := errors.New("synthetic-error-secret\x1b[31m")
			c := console.Console{Out: &diag, In: bufio.NewReader(strings.NewReader("y\n"))}
			cmd := New(Options{Output: output.New(io.Discard, &diag, locale.English), Confirm: c.Confirm,
				Repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
					if stage == "preview" {
						return nil, secretErr
					}
					return terminalRepairPlan{commit: func() error { return secretErr }}, nil
				})})
			cmd.SetArgs([]string{"id", "--from", "source"})
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			err := cmd.Execute()
			if !errors.Is(err, secretErr) || !strings.Contains(err.Error(), "cannot "+stage+" repair") {
				t.Fatal("repair failure did not preserve the cause and safe stage")
			}
			commandtest.AssertRepairRedacted(t, diag.String()+err.Error()+interaction.ErrorText(locale.SimplifiedChinese, err, "operation failed"))
		})
	}
}
