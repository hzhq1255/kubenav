package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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

func (a Options) probeEntries(ctx context.Context, targets []model.Entry, timeout time.Duration, format protocol.Format) error {
	rows, err := interaction.CollectProbes(ctx, a.Lang, a.Observation, targets, timeout)
	if len(rows) == 0 {
		return err
	}
	return a.finishProbes(rows, format, len(targets) > 1)
}

func (a Options) finishProbes(rows []interaction.ProbeRow, format protocol.Format, batch bool) error {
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

func (a Options) probeResultError(result kube.Result) error {
	reason := probe.FailureReason(result)
	if reason == "" {
		return nil
	}
	return fmt.Errorf(a.Lang.Text("probe failed: %s"), a.Lang.Text(reason))
}

// Diagnostics 按目标顺序保存脱敏诊断，供终端逐行输出。
type Diagnostics []string

func (d Diagnostics) Error() string { return strings.Join(d, "\n") }

// 一个目标未能读取时不虚构结果。历史保存失败不改变已经取得的探测结论。
func (a Options) writeMachineProbes(rows []interaction.ProbeRow, format protocol.Format) error {
	items := make([]protocol.Probe, 0, len(rows))
	var failures Diagnostics
	for _, row := range rows {
		failure := row.Err
		if row.Result.Status != "" {
			items = append(items, protocol.ProjectProbe(row.Name, row.ID, row.Result))
			if failure == nil {
				failure = a.probeResultError(row.Result)
			}
		}
		if failure != nil {
			message := failure.Error()
			if row.ID != "" {
				message = row.ID + ": " + message
			}
			failures = append(failures, message)
		}
	}
	if len(items) != 0 {
		if err := protocol.Write(a.Out, items, format); err != nil {
			return err
		}
	}
	if len(failures) != 0 {
		return failures
	}
	return nil
}

func (a Options) writeProbeResults(rows []interaction.ProbeRow) {
	if len(rows) == 0 {
		return
	}
	u := view.New(a.Out, a.Lang)
	u.Heading(a.Lang.Text("Probe results"))
	names := make(map[string]int, len(rows))
	for _, row := range rows {
		names[presentation.Display(row.Name)]++
	}
	for _, row := range rows {
		name := u.Value(row.Name)
		if names[name] > 1 && row.ID != "" {
			name += " (" + presentation.Display(row.ID) + ")"
		}
		status := a.Lang.ProbeStatusText(row.Result.Status)
		if status == "" {
			status = a.Lang.Text("not checked")
		}
		service := interaction.DetailField{Label: "Service", Value: status, Role: interaction.ServiceRole(row.Result.Status)}
		version := interaction.Field("Kubernetes version", row.Result.Version)
		servicePrefix := u.Label(service.Label) + u.LabelGap()
		versionPrefix := u.Label(version.Label) + u.LabelGap()
		nameLine := presentation.Indent + name
		statusLine := servicePrefix + status
		versionLine := versionPrefix + u.Value(version.Value)
		const gap = "  "
		var info []interaction.DetailField
		if render.Width(nameLine+gap+statusLine) <= u.Width {
			line := presentation.Indent + u.Paint(name, presentation.Heading) + gap + servicePrefix + u.Paint(status, service.Role)
			if u.Width >= presentation.Wide && render.Width(nameLine+gap+statusLine+gap+versionLine) <= u.Width {
				line += gap + versionLine
			} else {
				info = append(info, version)
			}
			fmt.Fprintln(a.Out, line)
		} else {
			u.Write(presentation.Indent, presentation.Indent+presentation.Indent, name, presentation.Heading, u.Sized)
			info = append(info, service, version)
		}
		identity := row.Result.Identity
		text := a.Lang.Text(identity)
		if identity == kube.Authentication {
			text = a.Lang.Text("identity authentication failed")
		}
		info = append(info, interaction.DetailField{Label: "Identity check", Value: text, Role: interaction.IdentityRole(identity)},
			interaction.Field("Review API attempts", interaction.ProbeReviewText(row.Result.ReviewAttempts, u.Dumb)))
		if row.Err != nil {
			info = append(info, interaction.DetailField{Label: "Problem", Value: a.Lang.Localize(row.Err).Error(), Role: presentation.Failure})
		}
		u.Fields(presentation.Indent+presentation.Indent, info...)
	}
}
