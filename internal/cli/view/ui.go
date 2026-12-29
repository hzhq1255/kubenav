package view

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

var cliStyles = [...]string{
	presentation.Heading: sgrBold, presentation.Focus: "\x1b[36m", presentation.Success: sgrGreen,
	presentation.Warning: sgrYellow, presentation.Failure: sgrRed, presentation.Decoration: sgrDim,
}

type UI struct {
	Out         io.Writer
	Lang        locale.Language
	Width       int
	Sized, ANSI bool
	Dumb        bool
}

// 预览由多个独立字段组成。保留首次输出错误，避免未显示完整预览仍进入确认。
type PreviewWriter struct {
	out io.Writer
	err error
}

func NewPreview(out io.Writer, lang locale.Language) (UI, *PreviewWriter) {
	// 包装前读取原终端的宽度和颜色能力。
	u := New(out, lang)
	output := &PreviewWriter{out: out}
	u.Out = output
	return u, output
}

func (w *PreviewWriter) Check() error {
	if w.err != nil {
		return errors.New("cannot display complete preview")
	}
	return nil
}

func (w *PreviewWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.out.Write(p)
	if n < len(p) && err == nil {
		err = io.ErrShortWrite
	}
	w.err = err
	return n, err
}

func New(out io.Writer, lang locale.Language) UI {
	width := tableOutputWidth(out)
	return UI{out, lang, widthOrDefault(width), width > 0, colorEnabled(out), os.Getenv("TERM") == "dumb"}
}

func widthOrDefault(width int) int {
	if width <= 0 {
		return 80
	}
	return width
}

func (u UI) Paint(value string, role presentation.Role) string {
	if style := cliStyles[role]; u.ANSI && value != "" && style != "" {
		return style + value + sgrReset
	}
	return value
}

func (u UI) Blank() string {
	if u.Dumb {
		return "-"
	}
	return "—"
}

func (u UI) Value(value string) string {
	if value == "" {
		return u.Blank()
	}
	return presentation.Display(value)
}

func (u UI) Clip(value string, width int, middle bool) string {
	ellipsis := "…"
	if u.Dumb {
		ellipsis = "..."
	}
	return render.Clip(value, width, middle, ellipsis)
}

func (u UI) Heading(title string) {
	u.Write("", "", presentation.Display(title), presentation.Heading, u.Sized)
}

func (u UI) Note(text string, role presentation.Role) error {
	return u.Write("", presentation.Indent, presentation.Display(text), role, true)
}

func (u UI) Result(label, object string, role presentation.Role) error {
	return u.Write(u.Paint(u.Label(label), role)+u.LabelGap(), presentation.Indent, u.Value(object), presentation.Plain, u.Sized)
}

func (u UI) Label(label string) string { return u.Lang.Text(label) + u.Lang.Text(":") }

func (u UI) LabelGap() string {
	if u.Lang == locale.SimplifiedChinese {
		return ""
	}
	return " "
}

func (u UI) Fields(indent string, fields ...interaction.DetailField) {
	u.fieldsWithVerbatimValues(indent, 0, fields...)
}

func (u UI) fieldsWithVerbatimValues(indent string, verbatim int, fields ...interaction.DetailField) {
	if len(fields) == 0 {
		return
	}
	budget := u.Width - render.Width(indent)
	limit := min(budget/3, budget-26)
	labelWidth := 0
	for _, f := range fields {
		width := render.Width(u.Label(f.Label))
		if width <= limit {
			labelWidth = max(labelWidth, width)
		}
	}
	for i, f := range fields {
		label := u.Label(f.Label)
		width := render.Width(label)
		value := u.Value(f.Value)
		keepSpaces := i < verbatim
		switch {
		case width > limit:
			u.Write(indent, indent+presentation.Indent, label, presentation.Plain, true)
			u.writeValue(indent+presentation.Indent, indent+presentation.Indent, value, f.Role, u.Sized, keepSpaces)
		case u.Width < presentation.Wide:
			u.writeValue(indent+label+u.LabelGap(), indent+presentation.Indent, value, f.Role, u.Sized, keepSpaces)
		default:
			prefix := indent + label + strings.Repeat(" ", labelWidth-width+2)
			u.writeValue(prefix, strings.Repeat(" ", render.Width(prefix)), value, f.Role, u.Sized, keepSpaces)
		}
	}
}

func (u UI) Detail(title string, groups ...[]interaction.DetailField) {
	u.DetailWithLeadingVerbatimValues(title, 0, groups...)
}

// 首组的前 verbatim 个值按字格折行，不把值中的空格当成排版分隔符。
func (u UI) DetailWithLeadingVerbatimValues(title string, verbatim int, groups ...[]interaction.DetailField) {
	u.Heading(title)
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		if i > 0 {
			fmt.Fprintln(u.Out)
		}
		if i == 0 {
			u.fieldsWithVerbatimValues(presentation.Indent, verbatim, group...)
		} else {
			u.Fields(presentation.Indent, group...)
		}
	}
}

// label 可能已有样式；值始终先净化再排版。管道中的外部值保留完整行。
func (u UI) Write(prefix, continuation, text string, role presentation.Role, wrap bool) error {
	return u.writeValue(prefix, continuation, text, role, wrap, false)
}

func (u UI) writeValue(prefix, continuation, text string, role presentation.Role, wrap, keepSpaces bool) error {
	for {
		if !wrap {
			_, err := fmt.Fprintln(u.Out, prefix+u.Paint(text, role))
			return err
		}
		budget := max(2, u.Width-render.Width(stripStyle(prefix)))
		head, tail := render.SplitLine(text, budget, !keepSpaces)
		line := prefix + u.Paint(head, role)
		if !keepSpaces {
			line = strings.TrimRight(line, " ")
		}
		if _, err := fmt.Fprintln(u.Out, line); err != nil {
			return err
		}
		if tail == "" {
			return nil
		}
		prefix, text = continuation, tail
	}
}

func stripStyle(s string) string {
	for _, style := range cliStyles {
		if style != "" {
			s = strings.ReplaceAll(s, style, "")
		}
	}
	return strings.ReplaceAll(s, sgrReset, "")
}

func (u UI) HelpLine(indent, name, description string) {
	width := render.Width(indent + name)
	descriptionX := 38
	if u.Width < presentation.Wide {
		descriptionX = 32
	}
	if u.Width >= presentation.Narrow && width+2 <= descriptionX {
		prefix := indent + u.Paint(name, presentation.Focus) + strings.Repeat(" ", descriptionX-width)
		u.Write(prefix, strings.Repeat(" ", descriptionX), description, presentation.Plain, true)
		return
	}
	fmt.Fprintln(u.Out, indent+u.Paint(name, presentation.Focus))
	u.Write(indent+presentation.Indent, indent+presentation.Indent, description, presentation.Plain, true)
}
