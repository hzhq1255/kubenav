package show

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Item(string) (environment.Item, error)
		ConfigPath(string) string
	}
	Defaults interface{ DefaultID() string }
	output.Output
	Exact  func(string) (string, error)
	Choose func(string) (environment.Item, error)
}

func New(o Options) *cobra.Command {
	cmd := &cobra.Command{Use: "show [NAME|ID]", Short: "Show config details"}
	rawFormat := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		if cmd.Flags().Changed("output") {
			format, err := output.Structured.Parse(*rawFormat, true)
			if err != nil || len(args) != 1 {
				return cli.ErrSyntax
			}
			id, err := o.Exact(args[0])
			if err != nil {
				return err
			}
			item, err := o.Directory.Item(id)
			if err != nil {
				return err
			}
			return output.Machine(o.Output, format, protocol.Entries([]environment.Item{item}, o.Defaults.DefaultID(), o.Directory.ConfigPath)[0])
		}
		item, err := o.Choose(strings.Join(args, ""))
		if err != nil {
			return err
		}
		groups := interaction.EntryDetails(o.Lang, item, o.Defaults.DefaultID(), o.Directory.ConfigPath(item.ID))
		ui := o.Result()
		data := view.Details{Title: item.Name, Groups: groups}
		if ui.Sized && !ui.Dumb {
			data.Sections = interaction.EntrySections()
		}
		_ = output.Human(ui, data, view.PrintDetails)
		return nil
	}
	return cmd
}
