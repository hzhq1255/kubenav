package shell

import (
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/spf13/cobra"
)

type Options struct {
	Runtime interface {
		Scope() (string, error)
	}
	Choose func(query, title string) (activation.SwitchTarget, error)
	Launch func(string, activation.SwitchTarget, string, []string) error
}

func New(o Options) *cobra.Command {
	cmd := &cobra.Command{Use: "shell [NAME|ID]", Short: "Start an isolated shell"}
	var shell string
	cmd.Flags().StringVar(&shell, "shell", "", "Interactive shell executable")
	ns := cmd.Flags().StringP("namespace", "n", "", "Namespace for this copy")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("namespace") {
			if err := kube.ValidateNamespace(*ns); err != nil {
				return err
			}
		}
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		scope, err := o.Runtime.Scope()
		if err != nil {
			return err
		}
		if scope == "run" {
			return errs.New("cannot start shell inside run")
		}
		if cmd.Flags().Changed("shell") {
			if scope == "session" {
				return errs.New("exit the session before specifying --shell")
			}
			if shell == "" {
				return cli.ErrSyntax
			}
		} else if shell = os.Getenv("SHELL"); shell == "" {
			shell = "/bin/sh"
		}
		target, err := o.Choose(strings.Join(args, ""), "Current session · Choose a context")
		if err != nil {
			return err
		}
		return o.Launch("session", target, *ns, []string{shell, "-i"})
	}
	return cmd
}
