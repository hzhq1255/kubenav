package probe

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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
	Lang        locale.Language
	Out         io.Writer
	Choose      func([]environment.Item, string, string) (environment.Item, error)
}

func New(a Options) *cobra.Command {
	cmd := &cobra.Command{Use: "probe [NAME|ID]", Short: "Check API server availability"}
	all := cmd.Flags().Bool("all", false, "Probe all managed entries instead of selecting one")
	timeout := cmd.Flags().Duration("timeout", interaction.DefaultProbeTimeout, "Probe timeout (greater than 0 and at most 1m)")
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 || (*all && len(args) > 0) || *timeout <= 0 || *timeout > time.Minute {
			return cli.ErrSyntax
		}
		format, err := cli.ParseOutput(*output)
		if err != nil || (cmd.Flags().Changed("output") && format == cli.Table) {
			return cli.ErrSyntax
		}
		ctx := cmd.Context()
		if !*all && len(args) == 0 {
			report, err := a.Observation.ProbeCurrent(ctx, os.Getenv("KUBECONFIG"), *timeout)
			row := interaction.NewProbeRow(a.Lang, report.Name, report.ID, report.Result, err)
			if format == cli.Table && report.Status == "" {
				return row.Err
			}
			return a.finishProbes([]interaction.ProbeRow{row}, format, false)
		}
		if !*all && format == cli.Table {
			rows, err := a.Directory.Catalog()
			if err != nil {
				return interaction.ErrProbeTargets
			}
			item, err := a.Choose(rows, args[0], "Choose a context")
			if err != nil {
				return err
			}
			return a.probeEntries(ctx, []model.Entry{item.Entry}, *timeout, format)
		}
		targets, err := a.Directory.Entries()
		if err != nil {
			return interaction.ErrProbeTargets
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
			return errors.New("no entries to probe")
		}
		return a.probeEntries(ctx, targets, *timeout, format)
	}
	return cmd
}
