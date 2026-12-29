package show

import (
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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
	Out      io.Writer
	Lang     locale.Language
	Exact    func(string) (string, error)
	Choose   func(string) (environment.Item, error)
}

func New(o Options) *cobra.Command {
	cmd := &cobra.Command{Use: "show [NAME|ID]", Short: "Show config details"}
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		if cmd.Flags().Changed("output") {
			format, err := cli.ParseOutput(*output)
			if err != nil || format == cli.Table || len(args) != 1 {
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
			return protocol.Write(o.Out, protocol.Entries([]environment.Item{item}, o.Defaults.DefaultID(), o.Directory.ConfigPath)[0], format)
		}
		item, err := o.Choose(strings.Join(args, ""))
		if err != nil {
			return err
		}
		groups := interaction.EntryDetails(o.Lang, item, o.Defaults.DefaultID(), o.Directory.ConfigPath(item.ID))
		view.New(o.Out, o.Lang).Detail(item.Name, groups...)
		return nil
	}
	return cmd
}
