package commands

import (
	"fmt"
	"io"

	"github.com/spf13/pflag"
)

// writeMetadata 只处理完整的补全元数据请求，不初始化配置库或读取语言设置。
func writeMetadata(out io.Writer, args []string) bool {
	if len(args) < 2 || args[0] != "__command_metadata" {
		return false
	}
	if len(args) == 2 && args[1] == "commands" {
		for _, cmd := range newRoot(rootOptions{}).Commands() {
			fmt.Fprintln(out, cmd.Name())
		}
		return true
	}
	if len(args) != 3 || args[1] != "flags" {
		return false
	}
	for _, cmd := range newRoot(rootOptions{}).Commands() {
		if cmd.Name() != args[2] {
			continue
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Hidden {
				return
			}
			for _, name := range flagNames(f) {
				fmt.Fprintln(out, name)
			}
		})
		break
	}
	return true
}
