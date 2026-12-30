package current

import (
	"fmt"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/interaction"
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
	active, err := read(os.Getenv("KUBECONFIG"))
	if err != nil {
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
	title, groups := interaction.CurrentDetailFields(a.Lang, active, active.GlobalID(), os.Getenv("KUBECONFIG") != "")
	ui := a.Result()
	data := view.Details{Title: title, Groups: groups}
	if ui.Sized && ui.Width < presentation.Narrow {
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
		// 标题仍显示实际 context；长路径之后保留当前条目、作用域和命名空间。
		data.Verbatim = len(paths)
		data.Groups = [][]interaction.DetailField{sources, scope, refs}
	}
	_ = output.Human(ui, data, view.PrintDetails)
}
