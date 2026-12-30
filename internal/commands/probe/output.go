package probe

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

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
		status := interaction.ProbeStatusText(a.Lang, row.Result.Status)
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
