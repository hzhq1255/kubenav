package ns

import (
	"fmt"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Runtime interface {
		Scope() (string, error)
	}
	Switcher interface {
		Switch(env, namespace string) (activation.NamespaceChange, error)
		SwitchSelected(env, namespace string, target activation.NamespaceTarget) (activation.NamespaceChange, error)
	}
	Choose func(string) (string, activation.NamespaceTarget, error)
	Lang   locale.Language
	Local  bool
	Out    io.Writer
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand("ns [NAMESPACE]", "Switch the effective namespace", func(args []string) error {
		env := os.Getenv("KUBECONFIG")
		if _, err := o.Runtime.Scope(); err != nil {
			return err
		}
		var change activation.NamespaceChange
		var err error
		switch len(args) {
		case 0:
			name, target, chooseErr := o.Choose(env)
			if chooseErr != nil {
				return chooseErr
			}
			change, err = o.Switcher.SwitchSelected(env, name, target)
		case 1:
			change, err = o.Switcher.Switch(env, args[0])
		default:
			return cli.ErrSyntax
		}
		if err != nil {
			return err
		}
		u := view.New(o.Out, o.Lang)
		if err := u.Result("Updated namespace", fmt.Sprintf(o.Lang.Text("%s (%s)"), change.Namespace, change.Name), presentation.Success); err != nil {
			return err
		}
		if o.Local {
			return u.Note(o.Lang.Text("Only this session was updated."), presentation.Plain)
		}
		return u.Note(o.Lang.Text("This updates the shared managed entry for all terminals that use it."), presentation.Plain)
	})
}
