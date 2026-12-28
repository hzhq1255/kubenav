package rm

import (
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/spf13/cobra"
)

type Options struct {
	Lang    locale.Language
	Choose  func(string) (environment.Item, error)
	Planner interface {
		PlanRemoval(id, env string) (activation.RemovalPlan, error)
	}
	Preview func(activation.RemovalPreview, bool) error
	Confirm func(string) error
	Deleted func(name string)
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand("rm [NAME|ID]", "Preview references, then confirm deletion", func(args []string) error {
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		item, err := o.Choose(strings.Join(args, ""))
		if err != nil {
			return err
		}
		plan, err := o.Planner.PlanRemoval(item.ID, os.Getenv("KUBECONFIG"))
		if plan != nil {
			if writeErr := o.Preview(plan.Preview(), err == nil); writeErr != nil {
				return writeErr
			}
		}
		if err != nil {
			return err
		}
		if err := o.Confirm(o.Lang.Text("Delete this entry and its credential file?")); err != nil {
			return err
		}
		if err := plan.Commit(); err != nil {
			return err
		}
		o.Deleted(plan.Preview().Entry.Name)
		return nil
	})
}
