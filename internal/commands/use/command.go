package use

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

const Name = "use"

type Options struct {
	Runtime interface {
		Scope() (string, error)
	}
	Switcher interface {
		PrepareSwitch(activation.SwitchTarget) (bool, error)
		SwitchDefault(activation.SwitchTarget) (activation.SwitchResult, error)
	}
	Choose func(query, title string) (activation.SwitchTarget, error)
	Notice func(string, kube.RelativeReferences) string
	output.Output
	Local bool
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand(Name+" [NAME|ID]", "Switch the active session or global default", func(args []string) error {
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		scope, err := o.Runtime.Scope()
		if err != nil {
			return err
		}
		title := "Global default · Choose a context"
		if scope != "global" {
			title = "Current session · Choose a context"
		}
		target, err := o.Choose(strings.Join(args, ""), title)
		if err != nil {
			return err
		}
		adopted, err := o.Switcher.PrepareSwitch(target)
		if err != nil {
			return err
		}
		if adopted {
			_ = o.Noticef(presentation.Warning, "Config changed; switching will use the current file.")
		}
		entry, err := o.Switcher.SwitchDefault(target)
		if err != nil {
			return err
		}
		label := "Switched global default"
		if o.Local {
			label = "Switched session"
		}
		u := o.Result()
		if err := u.Result(label, entry.Name+" ("+entry.ID+")", presentation.Success); err == nil && u.Sized && !u.Dumb {
			u.Fields(presentation.Indent, interaction.Field("API Server", entry.ServerOrigin),
				interaction.Field("Namespace", interaction.NamespaceLabel(o.Lang, entry.Namespace, entry.NamespaceImplicit)))
		}
		if notice := o.Notice(entry.ID, entry.RelativeReferences); notice != "" {
			o.Message().Note(notice, presentation.Warning)
		}
		return nil
	})
}
