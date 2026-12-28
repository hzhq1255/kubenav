package terminal

import (
	"fmt"

	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) probeOptions() probecmd.Options {
	return probecmd.Options{
		Directory: a.directory, Observation: a.observation, Lang: a.lang, Out: a.out,
		Choose: a.chooseFrom, Results: a.writeProbeResults,
	}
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
