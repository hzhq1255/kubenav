package ns

import (
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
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
	Choose  func(string) (string, activation.NamespaceTarget, error)
	Updated func(activation.NamespaceChange) error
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
		return o.Updated(change)
	})
}
