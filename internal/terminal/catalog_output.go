package terminal

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/protocol"
)

const catalogOutputTable protocol.Format = "table"

func parseCatalogOutput(value string) (protocol.Format, error) {
	switch format := protocol.Format(strings.ToLower(strings.TrimSpace(value))); format {
	case "", catalogOutputTable:
		return catalogOutputTable, nil
	case protocol.JSON, protocol.YAML:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported output format %q (choose table, json or yaml)", value)
	}
}
