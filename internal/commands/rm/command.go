package rm

import (
	"io"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Lang    locale.Language
	Choose  func(string) (environment.Item, error)
	Planner interface {
		PlanRemoval(id, env string) (activation.RemovalPlan, error)
	}
	Out, ErrOut io.Writer
	Confirm     func(string) error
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
			u, output := view.NewPreview(o.ErrOut, o.Lang)
			writePreview(u, plan.Preview(), err == nil)
			if writeErr := output.Check(); writeErr != nil {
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
		view.New(o.Out, o.Lang).Result("Deleted entry and credential file", plan.Preview().Entry.Name, presentation.Success)
		return nil
	})
}

func writePreview(u view.UI, preview activation.RemovalPreview, includeReferences bool) {
	tr := u.Lang.Text
	u.Heading(tr("Delete entry"))
	u.Fields(presentation.Indent, interaction.Field("Name", preview.Entry.Name), interaction.Field("ID", preview.Entry.ID),
		interaction.Field("Config file", preview.Path), interaction.Field("API Server", preview.Server))
	if !includeReferences {
		return
	}
	u.Note(tr("Global default: not referenced"), presentation.Plain)
	if preview.Copies > 0 {
		u.Note(tr("Active sessions will keep using their copies after deletion."), presentation.Warning)
	}
	for _, ref := range preview.References {
		label := "Referenced by this session's KUBECONFIG"
		if ref.Err != nil {
			label = "Could not check KUBECONFIG path"
		}
		u.Fields(presentation.Indent, interaction.DetailField{Label: label, Value: ref.Path, Role: presentation.Warning})
	}
	u.Note(tr("Other shells may still reference this config; they cannot be checked here."), presentation.Warning)
}
