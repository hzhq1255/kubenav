package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/spf13/cobra"
)

const defaultProbeTimeout = 5 * time.Second

var errProbeTargets = errors.New("cannot read probe targets")

func (a app) newProbeCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "probe [NAME|ID]", Short: "Check API server availability"}
	all := cmd.Flags().Bool("all", false, "Probe all managed entries instead of selecting one")
	timeout := cmd.Flags().Duration("timeout", defaultProbeTimeout, "Probe timeout (greater than 0 and at most 1m)")
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 || (*all && len(args) > 0) || *timeout <= 0 || *timeout > time.Minute {
			return flagSyntax
		}
		format, err := parseCatalogOutput(*output)
		if err != nil || (cmd.Flags().Changed("output") && format == catalogOutputTable) {
			return flagSyntax
		}
		ctx := cmd.Context()
		if !*all && len(args) == 0 {
			report, err := a.observation.ProbeCurrent(ctx, os.Getenv("KUBECONFIG"), *timeout)
			row := newProbeRow(a.lang, report.Name, report.ID, report.Result, err)
			if format == catalogOutputTable && report.Status == "" {
				return row.err
			}
			return a.finishProbes([]probeRow{row}, format, false)
		}
		if !*all && format == catalogOutputTable {
			rows, err := a.directory.Catalog()
			if err != nil {
				return errProbeTargets
			}
			item, err := a.chooseFrom(rows, args[0], "Choose a context")
			if err != nil {
				return err
			}
			return a.probeEntries(ctx, []model.Entry{item.Entry}, *timeout, format)
		}
		targets, err := a.directory.Entries()
		if err != nil {
			return errProbeTargets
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

func (a app) probeEntries(ctx context.Context, targets []model.Entry, timeout time.Duration, format catalogOutputFormat) error {
	rows, err := collectProbes(ctx, a.lang, a.observation, targets, timeout)
	if len(rows) == 0 {
		return err
	}
	return a.finishProbes(rows, format, len(targets) > 1)
}

func newProbeRow(lang locale.Language, name, id string, result kube.Result, err error) probeRow {
	// 只展示固定诊断，不把存储错误中的路径或下游正文交给任何渲染器。
	if err != nil {
		switch {
		case errors.Is(err, probe.ErrConfigChanged):
			err = errors.New(lang.Text(probe.ErrConfigChanged.Error()))
		case errors.Is(err, activation.ErrSourceChanged):
			err = errors.New(lang.Text(activation.ErrSourceChanged.Error()))
		default:
			message := "cannot probe this target"
			if result.Status != "" {
				message = "could not save probe history"
			}
			err = errors.New(lang.Text(message))
		}
	}
	return probeRow{name: name, id: id, result: result, err: err}
}

func collectProbes(ctx context.Context, lang locale.Language, observation probe.EntryProber, targets []model.Entry, timeout time.Duration) ([]probeRow, error) {
	results, err := probe.Batch(ctx, observation, targets, timeout)
	rows := make([]probeRow, len(results))
	for i, item := range results {
		rows[i] = newProbeRow(lang, item.Name, item.ID, item.Result, item.Err)
	}
	return rows, err
}

func (a app) finishProbes(rows []probeRow, format catalogOutputFormat, batch bool) error {
	if format != catalogOutputTable {
		return a.writeMachineProbes(rows, format)
	}
	a.writeProbeResults(rows)
	for _, row := range rows {
		err := row.err
		if err == nil {
			err = a.probeResultError(row.result)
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

type probeRow struct {
	name, id string
	result   kube.Result
	err      error
}

func (a app) writeProbeResults(rows []probeRow) {
	if len(rows) == 0 {
		return
	}
	u := newCLIUI(a.out, a.lang)
	u.heading(a.lang.Text("Probe results"))
	names := make(map[string]int, len(rows))
	for _, row := range rows {
		names[presentation.Display(row.name)]++
	}
	for _, row := range rows {
		name := u.value(row.name)
		if names[name] > 1 && row.id != "" {
			name += " (" + presentation.Display(row.id) + ")"
		}
		status := a.lang.ProbeStatusText(row.result.Status)
		if status == "" {
			status = a.lang.Text("not checked")
		}
		service := detailField{"Service", status, serviceRole(row.result.Status)}
		version := field("Kubernetes version", row.result.Version)
		servicePrefix := u.label(service.label) + u.labelGap()
		versionPrefix := u.label(version.label) + u.labelGap()
		nameLine := presentation.Indent + name
		statusLine := servicePrefix + status
		versionLine := versionPrefix + u.value(version.value)
		const gap = "  "
		var info []detailField
		if render.Width(nameLine+gap+statusLine) <= u.width {
			line := presentation.Indent + u.paint(name, presentation.Heading) + gap + servicePrefix + u.paint(status, service.role)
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
		identity := row.result.Identity
		text := a.lang.Text(identity)
		if identity == kube.Authentication {
			text = a.lang.Text("identity authentication failed")
		}
		info = append(info, detailField{"Identity check", text, identityRole(identity)},
			field("Review API attempts", probeReviewText(row.result.ReviewAttempts, u.dumb)))
		if row.err != nil {
			info = append(info, detailField{"Problem", a.lang.Localize(row.err).Error(), presentation.Failure})
		}
		u.fields(presentation.Indent+presentation.Indent, info...)
	}
}

func probeReviewText(attempts []kube.ReviewAttempt, dumb bool) string {
	parts := make([]string, 0, len(attempts))
	delimiter, blank := " → ", "—"
	if dumb {
		delimiter, blank = " -> ", "-"
	}
	for _, attempt := range attempts {
		status := blank
		if attempt.HTTPStatus != 0 {
			status = strconv.Itoa(attempt.HTTPStatus)
		}
		parts = append(parts, attempt.Version+":"+status)
	}
	return strings.Join(parts, delimiter)
}
