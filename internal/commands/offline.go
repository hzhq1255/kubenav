package commands

import (
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/protocol"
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

var schemaCommands = map[string]struct {
	typ  reflect.Type
	help string
}{
	"ls":      {reflect.TypeFor[[]protocol.Entry](), "Print the JSON Schema offline; use alone. Array of entries; status is not live."},
	"show":    {reflect.TypeFor[protocol.Entry](), "Print the JSON Schema offline; use alone. One ls entry, no target needed."},
	"current": {reflect.TypeFor[protocol.Current](), "Print the JSON Schema offline; use alone. entry and globalDefault may each be null."},
	"probe":   {reflect.TypeFor[[]protocol.Probe](), "Print the JSON Schema offline; use alone. Results form an array; success does not prove identity."},
}

// 在读取设置和构造库之前处理离线请求。由命令自己的选项集区分选项、
// 其他选项的值以及 -- 后的字面目标，不截获 run 的子进程参数。
func offlineSchema(out io.Writer, args []string) (bool, error) {
	if len(args) < 2 {
		return false, nil
	}
	spec, ok := schemaCommands[args[0]]
	if !ok {
		return false, nil
	}
	// 只解析到最后一个候选词。后续的错误不能把已经作为值消费的
	// --schema 变成离线请求；候选词之前的解析错误则必须在读库前拒绝。
	end := len(args)
	for end > 1 && args[end-1] != "--schema" && !strings.HasPrefix(args[end-1], "--schema=") {
		end--
	}
	if end == 1 {
		return false, nil
	}
	cmd := find(newRoot(rootOptions{}), args[0])
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(args[1:end]); err != nil {
		return true, cli.ErrSyntax
	}
	flags := cmd.Flags()
	if !flags.Changed("schema") {
		// 字面参数仍走普通命令路径，包括其他选项的本地化报错。
		return false, nil
	}
	enabled, _ := flags.GetBool("schema")
	if !enabled || len(args) != 2 {
		return true, cli.ErrSyntax
	}
	return true, protocol.WriteSchema(out, spec.typ)
}
