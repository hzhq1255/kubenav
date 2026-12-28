package tui

import (
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/spf13/cobra"
)

func New(start func() error) *cobra.Command {
	return cli.ExactCommand("tui", "Open the terminal library manager", func(args []string) error {
		if len(args) != 0 {
			return cli.ErrSyntax
		}
		return start()
	})
}
