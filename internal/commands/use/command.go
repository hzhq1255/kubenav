package use

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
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
	Choose   func(query, title string) (activation.SwitchTarget, error)
	Adopted  func()
	Switched func(activation.SwitchResult)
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
			o.Adopted()
		}
		entry, err := o.Switcher.SwitchDefault(target)
		if err != nil {
			return err
		}
		o.Switched(entry)
		return nil
	})
}
