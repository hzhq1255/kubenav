package output

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"golang.org/x/sys/unix"
)

type Output struct {
	stdout, stderr io.Writer
	Lang           i18n.Language
	machine        machinePrinter
}

func New(stdout, stderr io.Writer, lang i18n.Language) Output {
	return Output{stdout: stdout, stderr: stderr, Lang: lang}
}

type Operation struct {
	view.UI
	target *writer
}

func (o Output) operation(out io.Writer) Operation {
	// 宽度和颜色取决于原始流；不能把包装后的 writer 用于终端交接。
	u := view.New(out, o.Lang)
	w := &writer{out: out}
	u.Out = w
	return Operation{u, w}
}

func (o Output) Result() Operation  { return o.operation(o.stdout) }
func (o Output) Message() Operation { return o.operation(o.stderr) }
func (op Operation) Err() error     { return op.target.err }

// ProgressWidth 每次重绘前重新检查原始提示流，后台任务不得清除前台行。
func (op Operation) ProgressWidth() int {
	if !op.ANSI || op.Err() != nil {
		return 0
	}
	if tty, ok := op.target.out.(*os.File); ok {
		group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
		if err != nil || group != unix.Getpgrp() {
			return 0
		}
	}
	u := view.New(op.target.out, op.Lang)
	if !u.Sized {
		return 0
	}
	return u.Width
}

// ExplicitError 供只按底层写错决定退出码的旧通知使用。底层主动返回的
// io.ErrShortWrite 仍算写错；检查输出完整性应使用 Err。
func (op Operation) ExplicitError() error {
	if op.target.implicitShort {
		return nil
	}
	return op.Err()
}

func (op Operation) CheckPreview() error {
	return errs.Wrap(op.Err(), "cannot display complete preview")
}

func (o Output) Success(label, value string) error {
	return o.Result().Result(label, value, presentation.Success)
}

func (o Output) Raw(text string) error { return Raw(o.stdout, text) }

func (o Output) Info(key string) error {
	return o.Result().Note(o.Lang.Text(key), presentation.Plain)
}

func (o Output) Noticef(role presentation.Role, key string, args ...any) error {
	text := fmt.Sprintf(o.Lang.Text(key), args...)
	return o.Message().Note(strings.TrimSuffix(text, "\n"), role)
}
