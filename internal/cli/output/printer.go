package output

import (
	"fmt"
	"io"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

// Human 的排版函数只接收展示数据与受检界面。调用方按原命令契约决定退出状态。
func Human[T any](op Operation, data T, print func(view.UI, T)) error {
	print(op.UI, data)
	return op.Err()
}

type projection interface {
	protocol.Entry | []protocol.Entry | protocol.Current | []protocol.Probe
}

type machinePrinter func(io.Writer, any, protocol.Format) error

// WithMachinePrinter 只替换本次输出的编码函数。Machine 在调用前限定公开投影类型和可用格式。
func (o Output) WithMachinePrinter(print machinePrinter) Output {
	o.machine = print
	return o
}

func Machine[T projection](o Output, format Format, data T) error {
	var encoding protocol.Format
	switch format {
	case JSON:
		encoding = protocol.JSON
	case YAML:
		encoding = protocol.YAML
	default:
		return fmt.Errorf("unsupported machine output format %q", format)
	}
	print := o.machine
	if print == nil {
		print = protocol.Write
	}
	w := &writer{out: o.stdout}
	err := print(w, data, encoding)
	if w.err != nil {
		err = w.err
	}
	return errs.Wrap(err, "cannot write command output")
}
