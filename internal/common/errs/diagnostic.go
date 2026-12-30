package errs

import "fmt"

// MessageKey 是可作为参数的固定原因键。语言选择和翻译留给界面。
type MessageKey string

// Diagnostic 不持有原始错误。切片访问返回副本。
type Diagnostic struct {
	target   string
	template string
	args     []any
}

func diagnostic(template string, args []any) Diagnostic {
	values := append([]any(nil), args...)
	for i, value := range values {
		switch value.(type) {
		case string, MessageKey, int:
		default:
			// 不保存可变引用、配置对象或下游 error，也不调用它们的格式化方法。
			values[i] = "?"
		}
	}
	return Diagnostic{template: template, args: values}
}

func (d Diagnostic) Template() string { return d.template }
func (d Diagnostic) Target() string   { return d.target }
func (d Diagnostic) Args() []any      { return append([]any(nil), d.args...) }

func (d Diagnostic) String() string {
	text := d.template
	if len(d.args) > 0 {
		text = fmt.Sprintf(text, d.args...)
	}
	if d.target != "" {
		return d.target + ": " + text
	}
	return text
}

// Diagnostics 只认可最外层明确选择的诊断，避免穿透安全说明。
func Diagnostics(err error) []Diagnostic {
	if e, ok := err.(*failure); ok {
		return append([]Diagnostic(nil), e.lines...)
	}
	return nil
}
