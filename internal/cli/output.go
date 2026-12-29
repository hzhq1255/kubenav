package cli

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/protocol"
)

const Table protocol.Format = "table"

func ParseOutput(value string) (protocol.Format, error) {
	switch format := protocol.Format(strings.ToLower(strings.TrimSpace(value))); format {
	case "", Table:
		return Table, nil
	case protocol.JSON, protocol.YAML:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported output format %q (choose table, json or yaml)", value)
	}
}
