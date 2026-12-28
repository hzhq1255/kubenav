package repair

import (
	"context"
	"errors"
	"flag"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/spf13/cobra"
)

type Options struct {
	Repairer importing.Repairer
	Lang     locale.Language
	Preview  func(importing.RepairPreview) error
	Confirm  func(string) error
	Repaired func(string) error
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
	if err := o.Preview(preview); err != nil {
		return errors.New("cannot display repair preview")
	}
	if err := o.Confirm(o.Lang.Text(interaction.RepairQuestion)); err != nil {
		if errors.Is(err, interaction.ErrCancelled) {
			return err
		}
		return errors.New("cannot complete repair confirmation")
	}
	if err := plan.Commit(); err != nil {
		return interaction.RepairCommitError(err)
	}
	return o.Repaired(preview.Name)
}
