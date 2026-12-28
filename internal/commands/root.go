package commands

import (
	"github.com/hzhq1255/kubenav/internal/commands/ls"
	"github.com/hzhq1255/kubenav/internal/commands/show"
	"github.com/spf13/cobra"
)

// NewRoot 也用于离线帮助、补全和 Schema。注册时不能访问配置库。
func NewRoot(list ls.Options, detail show.Options, others ...*cobra.Command) *cobra.Command {
	root := &cobra.Command{
		Use:               "kubenav",
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(ls.New(list), show.New(detail))
	root.AddCommand(others...)
	return root
}

func Find(root *cobra.Command, name string) *cobra.Command {
	for _, cmd := range root.Commands() {
		if cmd.Name() == name && !cmd.Hidden {
			return cmd
		}
	}
	return nil
}
