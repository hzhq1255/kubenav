package output

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/errs"
)

type Format string

const (
	Table Format = "table"
	JSON  Format = "json"
	YAML  Format = "yaml"
)

type Formats int

const (
	Structured Formats = iota
	WithTable
)

// 只有 ls 把显式空值和 table 当成人读格式。其他命令只允许省略参数。
func (allowed Formats) Parse(value string, explicit bool) (Format, error) {
	if !explicit {
		return Table, nil
	}
	switch format := Format(strings.ToLower(strings.TrimSpace(value))); format {
	case JSON, YAML:
		return format, nil
	case "", Table:
		if allowed == WithTable {
			return Table, nil
		}
	}
	return "", errs.Newf("unsupported output format %q (choose table, json or yaml)", value)
}
