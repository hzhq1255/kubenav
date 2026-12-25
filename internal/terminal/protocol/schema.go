package protocol

import (
	"io"
	"reflect"

	"github.com/invopop/jsonschema"
)

type Schema struct {
	typ  reflect.Type
	Help string
}

// Schemas 提供离线请求和帮助注册共用的命令定义。
func Schemas() map[string]Schema {
	return map[string]Schema{
		"ls":      {reflect.TypeFor[[]catalogMachineEntry](), "Print the JSON Schema offline; use alone. Array of entries; status is not live."},
		"show":    {reflect.TypeFor[catalogMachineEntry](), "Print the JSON Schema offline; use alone. One ls entry, no target needed."},
		"current": {reflect.TypeFor[currentMachineOutput](), "Print the JSON Schema offline; use alone. entry and globalDefault may each be null."},
		"probe":   {reflect.TypeFor[[]machineProbe](), "Print the JSON Schema offline; use alone. Results form an array; success does not prove identity."},
	}
}

// 保留既有类型名，避免改变离线 Schema 的定义与引用。
type CatalogEntry = catalogMachineEntry
type ProbeResult = machineProbe
type EntryRef = entryRef

func (spec Schema) Write(out io.Writer) error {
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
	return Write(out, schema, JSON)
}
