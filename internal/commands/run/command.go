package run

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/spf13/cobra"
)

type Options struct {
	output.Output
	Exact  func(string) (string, error)
	Launch func(string, activation.SwitchTarget, string, []string) error
}

func New(o Options) *cobra.Command {
	cmd := &cobra.Command{Use: "run NAME|ID -- CMD [ARG...]", Short: "Run a command with an isolated config"}
	ns := cmd.Flags().StringP("namespace", "n", "", "Namespace for this copy")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("namespace") {
			if err := kube.ValidateNamespace(*ns); err != nil {
				return err
			}
		}
		dash := cmd.ArgsLenAtDash()
		// run -- -NAME -- CMD 中，第一个分隔符保护以连字符开头的目标。
		if dash == 0 && len(args) > 1 && strings.HasPrefix(args[0], "-") && args[1] == "--" {
			args = append(args[:1:1], args[2:]...)
			dash = 1
		}
		if dash != 1 || len(args) < 2 || args[1] == "" {
			return cli.ErrSyntax
		}
		id, err := o.Exact(args[0])
		if err != nil {
			if u := o.Message(); err == environment.ErrNoMatch && u.Sized && !u.Dumb {
				return errs.Wrap(err, "No matching entries. run requires an exact name or ID. Check kubenav ls.")
			}
			return err
		}
		return o.Launch("run", activation.SwitchTarget{ID: id}, *ns, args[1:])
	}
	return cmd
}
