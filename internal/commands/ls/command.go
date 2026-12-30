package ls

import (
	"flag"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Catalog() ([]environment.Item, error)
		ConfigPath(string) string
	}
	Defaults interface{ DefaultID() string }
	output.Output
}

func New(o Options) *cobra.Command {
	var rawFormat string
	var cmd *cobra.Command
	var tags tagList
	cmd = cli.FlagCommand("ls [QUERY]", "List, search and filter managed contexts", func(fs *flag.FlagSet) func([]string) error {
		group := fs.String("group", "", "Filter by exact group")
		probeStatus := fs.String("status", "", "Filter by exact probe status")
		namespace := fs.String("namespace", "", "Filter by exact namespace")
		context := fs.String("context", "", "Filter by exact context")
		fs.Var(&tags, "tag", "Filter by tag (repeatable, comma-separated values are ANDed)")
		return func(args []string) error {
			return o.list(environment.Filter{
				Query:     strings.Join(args, " "),
				Group:     *group,
				Status:    interaction.CanonicalProbeStatus(o.Lang, *probeStatus),
				Namespace: *namespace,
				Context:   *context,
				Tags:      tags,
			}, rawFormat, cmd.Flags().Changed("output"))
		}
	})
	cmd.Flags().StringVarP(&rawFormat, "output", "o", "table", "Output format: table, json or yaml")
	return cmd
}

func (o Options) list(filter environment.Filter, rawFormat string, explicit bool) error {
	format, err := output.WithTable.Parse(rawFormat, explicit)
	if err != nil {
		return err
	}
	rows, err := o.Directory.Catalog()
	if err != nil {
		return err
	}
	if format != output.Table {
		defaultID := o.Defaults.DefaultID()
		entries := protocol.Entries(filter.Apply(rows), defaultID, o.Directory.ConfigPath)
		return output.Machine(o.Output, format, entries)
	}
	if len(rows) == 0 {
		_ = o.Info("The library is empty. Add an entry with kubenav import.")
		return nil
	}
	data := catalogRows(o.Defaults.DefaultID(), filter.Apply(rows), time.Now(), o.Lang)
	_ = output.Human(o.Result(), data, printCatalog)
	return nil
}

type tagList []string

func (t *tagList) String() string { return strings.Join(*t, ",") }

func (t *tagList) Set(value string) error {
	*t = append(*t, interaction.ParseTags(value)...)
	return nil
}
