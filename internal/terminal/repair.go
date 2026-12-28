package terminal

import (
	"context"
	"errors"
	"flag"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) newRepairCommand() *cobra.Command {
	return cli.FlagCommand("repair ID --from FILE", "Preview and repair a damaged entry by full ID", func(fs *flag.FlagSet) func([]string) error {
		from := fs.String("from", "", "Use this trusted local kubeconfig for repair")
		return func(args []string) error {
			if len(args) != 1 || strings.TrimSpace(*from) == "" {
				return cli.ErrSyntax
			}
			return a.repair(args[0], *from)
		}
	})
}

func (a app) repair(id, from string) error {
	// 修复必须直接使用专用读取路径，普通目录读取可能因 v1 迁移失败而拒绝访问。
	plan, err := a.repairer.PlanRepair(context.Background(), id, from)
	if err != nil {
		return interaction.RepairPreviewError(err)
	}
	preview := plan.Preview()
	u, output := newPreviewUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Repair preview"))
	u.fields(presentation.Indent, interaction.RepairFields(a.lang, preview)...)
	for _, note := range interaction.RepairNotes(preview) {
		u.note(a.lang.Text(note), presentation.Warning)
	}
	u.note(a.lang.Text(interaction.RepairRescueWarning), presentation.Warning)
	if output.err != nil {
		return errors.New("cannot display repair preview")
	}
	if err := a.console.confirm(a.lang.Text(interaction.RepairQuestion)); err != nil {
		if errors.Is(err, interaction.ErrCancelled) {
			return err
		}
		return errors.New("cannot complete repair confirmation")
	}
	if err := plan.Commit(); err != nil {
		return interaction.RepairCommitError(err)
	}
	return newCLIUI(a.out, a.lang).result("Repaired entry", preview.Name, presentation.Success)
}
