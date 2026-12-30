package output

import (
	"io"

	"github.com/hzhq1255/kubenav/internal/common/errs"
)

// 一次输出只保留首错。后续诊断、提示和结果各自使用新的 writer。
type writer struct {
	out           io.Writer
	err           error
	implicitShort bool
}

func (w *writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.out.Write(p)
	if n < len(p) && err == nil {
		w.implicitShort = true
		err = io.ErrShortWrite
	}
	w.err = err
	return n, err
}

// Raw 保留单值和提示符协议的原始字节，不做翻译、排版或换行。
func Raw(out io.Writer, text string) error {
	_, err := io.WriteString(&writer{out: out}, text)
	return errs.Wrap(err, "cannot write command output")
}
