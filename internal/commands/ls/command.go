package ls

import (
	"flag"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Catalog() ([]environment.Item, error)
		ConfigPath(string) string
	}
	Defaults interface{ DefaultID() string }
	Out      io.Writer
	Lang     locale.Language
}

func New(o Options) *cobra.Command {
	var output string
	var tags tagList
	cmd := cli.FlagCommand("ls [QUERY]", "List, search and filter managed contexts", func(fs *flag.FlagSet) func([]string) error {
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
			}, output)
		}
	})
	cmd.Flags().StringVarP(&output, "output", "o", "table", "Output format: table, json or yaml")
	return cmd
}

func (o Options) list(filter environment.Filter, output string) error {
	format, err := cli.ParseOutput(output)
	if err != nil {
		return err
	}
	rows, err := o.Directory.Catalog()
	if err != nil {
		return err
	}
	if format != cli.Table {
		return protocol.WriteEntries(o.Out, filter.Apply(rows), o.Defaults.DefaultID(), o.Directory.ConfigPath, format)
	}
	if len(rows) == 0 {
		view.New(o.Out, o.Lang).Note(o.Lang.Text("The library is empty. Add an entry with kubenav import."), presentation.Plain)
		return nil
	}
	writeCatalogList(o.Out, o.Lang, o.Defaults.DefaultID(), filter.Apply(rows))
	return nil
}

type tagList []string

func (t *tagList) String() string { return strings.Join(*t, ",") }

func (t *tagList) Set(value string) error {
	*t = append(*t, interaction.ParseTags(value)...)
	return nil
}
