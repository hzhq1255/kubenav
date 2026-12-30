package probe

import (
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

// 一个目标未能读取时不虚构结果。历史保存失败不改变已经取得的探测结论。
func (a Options) writeMachineProbes(rows []interaction.ProbeRow, format output.Format) error {
	items := make([]protocol.Probe, 0, len(rows))
	var failures []error
	for _, row := range rows {
		failure := row.Err
		if row.Result.Status != "" {
			items = append(items, protocol.ProjectProbe(row.Name, row.ID, row.Result))
			if failure == nil {
				failure = a.probeResultError(row.Result)
			}
		}
		if failure != nil {
			failures = append(failures, errs.Target(row.ID, failure))
		}
	}
	if len(items) != 0 {
		if err := output.Machine(a.Output, format, items); err != nil {
			return err
		}
	}
	return errs.Join(failures...)
}

type probeDisplay struct {
	name             string
	service, version interaction.DetailField
	details          []interaction.DetailField
}

func (a Options) writeProbeResults(rows []interaction.ProbeRow) {
	if len(rows) == 0 {
		return
	}
	u := a.Result()
	data := make([]probeDisplay, 0, len(rows))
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
		identity := row.Result.Identity
		text := a.Lang.Text(identity)
		if identity == kube.Authentication {
			text = a.Lang.Text("identity authentication failed")
		}
		details := []interaction.DetailField{
			{Label: "Identity check", Value: text, Role: interaction.IdentityRole(identity)},
			interaction.Field("Review API attempts", interaction.ProbeReviewText(row.Result.ReviewAttempts, u.Dumb)),
		}
		if row.Err != nil {
			details = append(details, interaction.DetailField{Label: "Problem", Value: interaction.ErrorText(a.Lang, row.Err, "cannot probe this target"), Role: presentation.Failure})
		}
		data = append(data, probeDisplay{name, service, version, details})
	}
	_ = output.Human(u, data, printProbeResults)
}

func printProbeResults(u view.UI, rows []probeDisplay) {
	u.Heading(u.Lang.Text("Probe results"))
	for _, row := range rows {
		name, service, version := row.name, row.service, row.version
		status := service.Value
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
			u.Line(line)
		} else {
			u.Write(presentation.Indent, presentation.Indent+presentation.Indent, name, presentation.Heading, u.Sized)
			info = append(info, service, version)
		}
		u.Fields(presentation.Indent+presentation.Indent, append(info, row.details...)...)
	}
}
