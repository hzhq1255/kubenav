package protocol

import (
	"io"
	"reflect"

	"github.com/invopop/jsonschema"
)

func WriteSchema(out io.Writer, typ reflect.Type) error {
	r := jsonschema.Reflector{Anonymous: true, AllowAdditionalProperties: true}
	schema := r.ReflectFromType(typ)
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
