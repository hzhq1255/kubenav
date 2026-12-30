package cli

import (
	"flag"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/spf13/cobra"
)

var ErrSyntax = errs.New("invalid arguments; see 'kubenav --help'")

func ExactCommand(use, short string, run func([]string) error) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short,
		RunE: func(_ *cobra.Command, args []string) error { return run(args) },
	}
}

// 复用已有选项声明，由 Cobra 统一解析。
func FlagCommand(use, short string, define func(*flag.FlagSet) func([]string) error) *cobra.Command {
	fs := flag.NewFlagSet(strings.Fields(use)[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	run := define(fs)
	cmd := ExactCommand(use, short, run)
	cmd.Flags().AddGoFlagSet(fs)
	return cmd
}
