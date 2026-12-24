package terminal

import (
	"io"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
)

var schemaCommands = map[string]struct {
	typ  reflect.Type
	help string
}{
	"ls":      {reflect.TypeFor[[]catalogMachineEntry](), "Print the JSON Schema offline; use alone. Array of entries; status is not live."},
	"show":    {reflect.TypeFor[catalogMachineEntry](), "Print the JSON Schema offline; use alone. One ls entry, no target needed."},
	"current": {reflect.TypeFor[currentMachineOutput](), "Print the JSON Schema offline; use alone. entry and globalDefault may each be null."},
	"probe":   {reflect.TypeFor[[]machineProbe](), "Print the JSON Schema offline; use alone. Results form an array; success does not prove identity."},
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
	cmd := findCommand((app{}).cobraRoot(), args[0])
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(args[1:end]); err != nil {
		return true, flagSyntax
	}
	flags := cmd.Flags()
	if !flags.Changed("schema") {
		// 字面参数仍走普通命令路径，包括其他选项的本地化报错。
		return false, nil
	}
	enabled, _ := flags.GetBool("schema")
	if !enabled || len(args) != 2 {
		return true, flagSyntax
	}
	r := jsonschema.Reflector{Anonymous: true, AllowAdditionalProperties: true}
	schema := r.ReflectFromType(spec.typ)
	// nullable 将字段说明包进非空分支。把说明提升到属性本身，使 null 也有解释。
	for _, def := range schema.Definitions {
		if def.Properties == nil {
			continue
		}
		for prop := range def.Properties.ValuesFromOldest() {
			if len(prop.OneOf) == 2 && prop.OneOf[1].Type == "null" {
				prop.Description, prop.OneOf[0].Description = prop.OneOf[0].Description, ""
			}
		}
	}
	return true, writeMachine(out, schema, catalogOutputJSON)
}
