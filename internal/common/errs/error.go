// Package errs 将可展示的诊断与只用于追踪的原因分开保存。
package errs

import (
	"errors"
	"strings"
)

type failure struct {
	cause error
	lines []Diagnostic
}

func (e *failure) Error() string {
	var lines []string
	for _, d := range e.lines {
		lines = append(lines, d.String())
	}
	return strings.Join(lines, "\n")
}

func (e *failure) Unwrap() error { return e.cause }

func New(template string) error { return Newf(template) }

// Newf 仅接收固定模板和已审核的公开标量，不能传入下游错误。
func Newf(template string, args ...any) error {
	return &failure{lines: []Diagnostic{diagnostic(template, args)}}
}

func Wrap(cause error, template string) error { return Wrapf(cause, template) }

func Wrapf(cause error, template string, args ...any) error {
	if cause == nil {
		return nil
	}
	return &failure{cause: cause, lines: []Diagnostic{diagnostic(template, args)}}
}

// Target 给已审核的诊断添加目标标识，标识不参与翻译。
func Target(id string, err error) error {
	lines := Diagnostics(err)
	if len(lines) == 0 {
		return err
	}
	for i := range lines {
		lines[i].target = id
	}
	return &failure{cause: err, lines: lines}
}

// Join 按调用顺序合并公开诊断。未知错误仅保留原因，由入口选择回退。
func Join(items ...error) error {
	var lines []Diagnostic
	for _, err := range items {
		lines = append(lines, Diagnostics(err)...)
	}
	cause := errors.Join(items...)
	if len(lines) == 0 {
		return cause
	}
	return &failure{cause: cause, lines: lines}
}

// PrimaryDiagnostic 忽略普通包装的私有文字，只沿主原因复用已审核的外层说明。
func PrimaryDiagnostic(err error) error {
	selected, ok := Primary(err).(*failure)
	if !ok {
		return nil
	}
	if err == selected {
		return err
	}
	return &failure{cause: err, lines: selected.lines}
}

// Primary 只沿主原因判断状态。明确的外层诊断已选定失败，不能由内层取消或子进程状态改写。
func Primary(err error) error {
	for err != nil {
		switch e := err.(type) {
		case *failure:
			return err
		case interface{ Unwrap() []error }:
			items := e.Unwrap()
			if len(items) == 0 {
				return err
			}
			err = items[0]
		default:
			next := errors.Unwrap(err)
			if next == nil {
				return err
			}
			err = next
		}
	}
	return nil
}
