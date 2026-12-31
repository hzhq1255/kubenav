package current

import (
	"fmt"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func (a Options) currentMachine(format output.Format) error {
	env := os.Getenv("KUBECONFIG")
	cur, err := a.Reader.Current(env)
	if err != nil {
		return err
	}
	return output.Machine(a.Output, format, protocol.ProjectCurrent(cur))
}

func (a Options) current(mode currentOutput) error {
	read := a.Reader.Effective
	if mode == currentDetails {
		read = a.Reader.Current
	}
	env := os.Getenv("KUBECONFIG")
	active, err := read(env)
	if err != nil {
		if mode == currentDetails && env == "" && errs.Primary(err) == kube.ErrEffectiveConfig {
			if u := a.Message(); u.Sized && !u.Dumb {
				return errs.Wrap(err, "Cannot load the default kubeconfig (missing, unreadable or invalid; content omitted). If you just imported entries, run kubenav use to select one.")
			}
		}
		return err
	}
	details := active.Details
	name := details.Context
	if active.Managed != nil {
		name = active.Managed.Name
	}
	if mode == currentPrompt {
		_ = a.Raw(fmt.Sprintf("%s\n%s\n%s\n", presentation.Display(name), presentation.Display(details.Context), presentation.Display(details.Namespace)))
		return nil
	}
	if mode != currentDetails {
		var value string
		switch mode {
		case currentConfigName:
			value = name
		case currentContext:
			value = details.Context
		case currentUser:
			value = details.User
		case currentCluster:
			value = details.Cluster
		case currentNamespace:
			value = details.Namespace
			if value == "" {
				value = "default"
			}
		}
		return a.Raw(presentation.Display(value) + "\n")
	}
	a.writeCurrentDetails(active)
	return nil
}

func (a Options) writeCurrentDetails(active activation.Current) {
	fromEnv := os.Getenv("KUBECONFIG") != ""
	title, groups := interaction.CurrentDetailFields(a.Lang, active, active.GlobalID(), fromEnv)
	ui := a.Result()
	if ui.Sized && !ui.Dumb {
		title = interaction.CurrentHeading(a.Lang, active, fromEnv)
	}
	data := view.Details{Title: title, Groups: groups}
	if ui.Sized && !ui.Dumb {
		data.Sections = interaction.CurrentSections()
		data.Verbatim = len(active.Sources)
		data.VerbatimGroup = 2
	}
	if ui.Sized && (!ui.Dumb || ui.Width < presentation.Wide) {
		scope, refs, sources := groups[0], groups[1], groups[2]
		// 按加载优先级完整列出路径，实际各引用仍标明它来自哪一项。
		paths, origins := sources[:len(active.Sources)], sources[len(active.Sources):]
		for i, origin := range origins {
			for _, path := range paths {
				if path.Value != "" && origin.Value == path.Value {
					origins[i].Value = path.Label
					break
				}
			}
		}
		// 长路径之后保留当前条目、作用域和命名空间。
		if ui.Width < presentation.Wide {
			if s := data.Sections; len(s) > 0 {
				data.Sections = []string{s[2], s[0], s[1]}
			}
			data.VerbatimGroup = 0
			data.Verbatim = len(paths)
			data.Groups = [][]interaction.DetailField{sources, scope, refs}
		}
	}
	_ = output.Human(ui, data, view.PrintDetails)
}
