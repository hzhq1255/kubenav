package terminal

import (
	"fmt"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) newTUICommand() *cobra.Command {
	return cli.ExactCommand("tui", "Open the terminal library manager", func(args []string) error {
		if len(args) != 0 {
			return cli.ErrSyntax
		}
		return a.tui()
	})
}

// 补全允许尾随参数，但只有不带参数时绕过语言偏好。
func (a app) completeCommand(_ []string) error {
	entries, err := a.directory.Entries()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		fmt.Fprintf(a.out, "%s\n%s\n", entry.ID, presentation.Display(entry.Name))
	}
	return nil
}
