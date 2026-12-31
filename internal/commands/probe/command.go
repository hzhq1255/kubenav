package probe

import (
	"os"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Catalog() ([]environment.Item, error)
		Entries() ([]model.Entry, error)
	}
	Observation probe.Observation
	output.Output
	Choose func([]environment.Item, string, string) (environment.Item, error)
}

func New(a Options) *cobra.Command {
	cmd := &cobra.Command{Use: "probe [NAME|ID]", Short: "Check API server availability"}
	all := cmd.Flags().Bool("all", false, "Probe all managed entries instead of selecting one")
	timeout := cmd.Flags().Duration("timeout", interaction.DefaultProbeTimeout, "Probe timeout (greater than 0 and at most 1m)")
	rawFormat := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 || (*all && len(args) > 0) || *timeout <= 0 || *timeout > time.Minute {
			return cli.ErrSyntax
		}
		format, err := output.Structured.Parse(*rawFormat, cmd.Flags().Changed("output"))
		if err != nil {
			return cli.ErrSyntax
		}
		ctx := cmd.Context()
		if !*all && len(args) == 0 {
			report, err := a.Observation.ProbeCurrent(ctx, os.Getenv("KUBECONFIG"), *timeout)
			row := interaction.NewProbeRow(report.Name, report.ID, report.Result, err)
			if format == output.Table && report.Status == "" {
				return row.Err
			}
			return a.finishProbes([]interaction.ProbeRow{row}, format, false)
		}
		if !*all && format == output.Table {
			rows, err := a.Directory.Catalog()
			if err != nil {
				return interaction.ProbeTargetsError(err)
			}
			item, err := a.Choose(rows, args[0], "Choose a context")
			if err != nil {
				return err
			}
			return a.probeEntries(ctx, []model.Entry{item.Entry}, *timeout, format, false)
		}
		targets, err := a.Directory.Entries()
		if err != nil {
			return interaction.ProbeTargetsError(err)
		}
		if !*all {
			id, err := environment.ExactID(targets, args[0])
			if err != nil {
				return err
			}
			for _, entry := range targets {
				if entry.ID == id {
					targets = []model.Entry{entry}
					break
				}
			}
		}
		if len(targets) == 0 {
			return errs.New("no entries to probe")
		}
		return a.probeEntries(ctx, targets, *timeout, format, *all)
	}
	return cmd
}
