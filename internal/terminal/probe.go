package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/spf13/cobra"
)

func (a app) newProbeCommand() *cobra.Command {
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
			report, err := a.observation.ProbeCurrent(ctx, os.Getenv("KUBECONFIG"), *timeout)
			row := interaction.NewProbeRow(a.lang, report.Name, report.ID, report.Result, err)
			if format == cli.Table && report.Status == "" {
				return row.Err
			}
			return a.finishProbes([]interaction.ProbeRow{row}, format, false)
		}
		if !*all && format == cli.Table {
			rows, err := a.directory.Catalog()
			if err != nil {
				return interaction.ErrProbeTargets
			}
			item, err := a.chooseFrom(rows, args[0], "Choose a context")
			if err != nil {
				return err
			}
			return a.probeEntries(ctx, []model.Entry{item.Entry}, *timeout, format)
		}
		targets, err := a.directory.Entries()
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

func (a app) probeEntries(ctx context.Context, targets []model.Entry, timeout time.Duration, format protocol.Format) error {
	rows, err := interaction.CollectProbes(ctx, a.lang, a.observation, targets, timeout)
	if len(rows) == 0 {
		return err
	}
	return a.finishProbes(rows, format, len(targets) > 1)
}

func (a app) finishProbes(rows []interaction.ProbeRow, format protocol.Format, batch bool) error {
	if format != cli.Table {
		return a.writeMachineProbes(rows, format)
	}
	a.writeProbeResults(rows)
	for _, row := range rows {
		err := row.Err
		if err == nil {
			err = a.probeResultError(row.Result)
		}
		if err != nil {
			if batch {
				return errors.New("one or more checks did not succeed")
			}
			return err
		}
	}
	return nil
}

func (a app) probeResultError(result kube.Result) error {
	reason := probe.FailureReason(result)
	if reason == "" {
		return nil
	}
	return fmt.Errorf(a.lang.Text("probe failed: %s"), a.lang.Text(reason))
}

func (a app) writeProbeResults(rows []interaction.ProbeRow) {
	if len(rows) == 0 {
		return
	}
	u := newCLIUI(a.out, a.lang)
	u.heading(a.lang.Text("Probe results"))
	names := make(map[string]int, len(rows))
	for _, row := range rows {
		names[presentation.Display(row.Name)]++
	}
	for _, row := range rows {
		name := u.value(row.Name)
		if names[name] > 1 && row.ID != "" {
			name += " (" + presentation.Display(row.ID) + ")"
		}
		status := a.lang.ProbeStatusText(row.Result.Status)
		if status == "" {
			status = a.lang.Text("not checked")
		}
		service := interaction.DetailField{Label: "Service", Value: status, Role: interaction.ServiceRole(row.Result.Status)}
		version := interaction.Field("Kubernetes version", row.Result.Version)
		servicePrefix := u.label(service.Label) + u.labelGap()
		versionPrefix := u.label(version.Label) + u.labelGap()
		nameLine := presentation.Indent + name
		statusLine := servicePrefix + status
		versionLine := versionPrefix + u.value(version.Value)
		const gap = "  "
		var info []interaction.DetailField
		if render.Width(nameLine+gap+statusLine) <= u.width {
			line := presentation.Indent + u.paint(name, presentation.Heading) + gap + servicePrefix + u.paint(status, service.Role)
			if u.width >= presentation.Wide && render.Width(nameLine+gap+statusLine+gap+versionLine) <= u.width {
				line += gap + versionLine
			} else {
				info = append(info, version)
			}
			fmt.Fprintln(a.out, line)
		} else {
			u.write(presentation.Indent, presentation.Indent+presentation.Indent, name, presentation.Heading, u.sized)
			info = append(info, service, version)
		}
		identity := row.Result.Identity
		text := a.lang.Text(identity)
		if identity == kube.Authentication {
			text = a.lang.Text("identity authentication failed")
		}
		info = append(info, interaction.DetailField{Label: "Identity check", Value: text, Role: interaction.IdentityRole(identity)},
			interaction.Field("Review API attempts", interaction.ProbeReviewText(row.Result.ReviewAttempts, u.dumb)))
		if row.Err != nil {
			info = append(info, interaction.DetailField{Label: "Problem", Value: a.lang.Localize(row.Err).Error(), Role: presentation.Failure})
		}
		u.fields(presentation.Indent+presentation.Indent, info...)
	}
}
