package protocol

import (
	"encoding/json"
	"fmt"
	"io"

	"sigs.k8s.io/yaml"
)

type Format string

const (
	JSON Format = "json"
	YAML Format = "yaml"
)

func Write(out io.Writer, entries any, format Format) error {
	switch format {
	case JSON:
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		return encoder.Encode(entries)
	case YAML:
		data, err := yaml.Marshal(entries)
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		return err
	default:
		return fmt.Errorf("unsupported machine output format %q", format)
	}
}
