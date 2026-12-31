package repair

import (
	"context"
	"flag"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Repairer importing.Repairer
	output.Output
	Confirm func(string) error
}

func New(o Options) *cobra.Command {
	return cli.FlagCommand("repair ID --from FILE", "Preview and repair a damaged entry by full ID", func(fs *flag.FlagSet) func([]string) error {
		from := fs.String("from", "", "Use this trusted local kubeconfig for repair")
		return func(args []string) error {
			if len(args) != 1 || strings.TrimSpace(*from) == "" {
				return cli.ErrSyntax
			}
			return o.repair(args[0], *from)
		}
	})
}

func (o Options) repair(id, from string) error {
	// 修复必须直接使用专用读取路径，普通目录读取可能因 v1 迁移失败而拒绝访问。
	plan, err := o.Repairer.PlanRepair(context.Background(), id, from)
	if err != nil {
		return interaction.RepairPreviewError(err)
	}
	preview := plan.Preview()
	u := o.Message()
	u.ReportHeading(o.Lang.Text("Repair preview"))
	u.Fields(presentation.Indent, interaction.RepairFields(o.Lang, preview)...)
	for _, note := range interaction.RepairNotes(preview) {
		u.Note(o.Lang.Text(note), presentation.Warning)
	}
	u.Note(o.Lang.Text(interaction.RepairRescueWarning), presentation.Warning)
	if err := u.Err(); err != nil {
		return errs.Wrap(err, "cannot display repair preview")
	}
	if err := o.Confirm(o.Lang.Text(interaction.RepairQuestion)); err != nil {
		if errs.Primary(err) == interaction.ErrCancelled {
			return err
		}
		return errs.Wrap(err, "cannot complete repair confirmation")
	}
	if err := plan.Commit(); err != nil {
		return interaction.RepairCommitError(err)
	}
	return errs.Wrap(o.Success("Repaired entry", preview.Name), "entry repaired, but could not display the result")
}
