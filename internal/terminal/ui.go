package terminal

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

type cliUI struct {
	out         io.Writer
	lang        locale.Language
	width       int
	sized, ansi bool
	dumb        bool
}

// 预览由多个独立字段组成。保留首次输出错误，避免未显示完整预览仍进入确认。
type previewWriter struct {
	out io.Writer
	err error
}

func newPreviewUI(out io.Writer, lang locale.Language) (cliUI, *previewWriter) {
	// 包装前读取原终端的宽度和颜色能力。
	u := newCLIUI(out, lang)
	output := &previewWriter{out: out}
	u.out = output
	return u, output
}

func (w *previewWriter) check() error {
	if w.err != nil {
		return errors.New("cannot display complete preview")
	}
	return nil
}

func (w *previewWriter) Write(p []byte) (int, error) {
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

func newCLIUI(out io.Writer, lang locale.Language) cliUI {
	width := tableOutputWidth(out)
	return cliUI{out, lang, widthOrDefault(width), width > 0, colorEnabled(out), os.Getenv("TERM") == "dumb"}
}

func widthOrDefault(width int) int {
	if width <= 0 {
		return 80
	}
	return width
}

func (u cliUI) paint(value string, role presentation.Role) string {
	if style := cliStyles[role]; u.ansi && value != "" && style != "" {
		return style + value + sgrReset
	}
	return value
}

func (u cliUI) blank() string {
	if u.dumb {
		return "-"
	}
	return "—"
}

func (u cliUI) value(value string) string {
	if value == "" {
		return u.blank()
	}
	return presentation.Display(value)
}

func (u cliUI) clip(value string, width int, middle bool) string {
	ellipsis := "…"
	if u.dumb {
		ellipsis = "..."
	}
	return render.Clip(value, width, middle, ellipsis)
}

func (u cliUI) heading(title string) {
	u.write("", "", presentation.Display(title), presentation.Heading, u.sized)
}

func (u cliUI) note(text string, role presentation.Role) error {
	return u.write("", presentation.Indent, presentation.Display(text), role, true)
}

func (u cliUI) result(label, object string, role presentation.Role) error {
	return u.write(u.paint(u.label(label), role)+u.labelGap(), presentation.Indent, u.value(object), presentation.Plain, u.sized)
}

func (u cliUI) label(label string) string { return u.lang.Text(label) + u.lang.Text(":") }

func (u cliUI) labelGap() string {
	if u.lang == locale.SimplifiedChinese {
		return ""
	}
	return " "
}

func (u cliUI) fields(indent string, fields ...interaction.DetailField) {
	u.fieldsWithVerbatimValues(indent, 0, fields...)
}

func (u cliUI) fieldsWithVerbatimValues(indent string, verbatim int, fields ...interaction.DetailField) {
	if len(fields) == 0 {
		return
	}
	budget := u.width - render.Width(indent)
	limit := min(budget/3, budget-26)
	labelWidth := 0
	for _, f := range fields {
		width := render.Width(u.label(f.Label))
		if width <= limit {
			labelWidth = max(labelWidth, width)
		}
	}
	for i, f := range fields {
		label := u.label(f.Label)
		width := render.Width(label)
		value := u.value(f.Value)
		keepSpaces := i < verbatim
		switch {
		case width > limit:
			u.write(indent, indent+presentation.Indent, label, presentation.Plain, true)
			u.writeValue(indent+presentation.Indent, indent+presentation.Indent, value, f.Role, u.sized, keepSpaces)
		case u.width < presentation.Wide:
			u.writeValue(indent+label+u.labelGap(), indent+presentation.Indent, value, f.Role, u.sized, keepSpaces)
		default:
			prefix := indent + label + strings.Repeat(" ", labelWidth-width+2)
			u.writeValue(prefix, strings.Repeat(" ", render.Width(prefix)), value, f.Role, u.sized, keepSpaces)
		}
	}
}

func (u cliUI) detail(title string, groups ...[]interaction.DetailField) {
	u.detailWithLeadingVerbatimValues(title, 0, groups...)
}

// 首组的前 verbatim 个值按字格折行，不把值中的空格当成排版分隔符。
func (u cliUI) detailWithLeadingVerbatimValues(title string, verbatim int, groups ...[]interaction.DetailField) {
	u.heading(title)
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		if i > 0 {
			fmt.Fprintln(u.out)
		}
		if i == 0 {
			u.fieldsWithVerbatimValues(presentation.Indent, verbatim, group...)
		} else {
			u.fields(presentation.Indent, group...)
		}
	}
}

// label 可能已有样式；值始终先净化再排版。管道中的外部值保留完整行。
func (u cliUI) write(prefix, continuation, text string, role presentation.Role, wrap bool) error {
	return u.writeValue(prefix, continuation, text, role, wrap, false)
}

func (u cliUI) writeValue(prefix, continuation, text string, role presentation.Role, wrap, keepSpaces bool) error {
	for {
		if !wrap {
			_, err := fmt.Fprintln(u.out, prefix+u.paint(text, role))
			return err
		}
		budget := max(2, u.width-render.Width(stripUIStyle(prefix)))
		head, tail := render.SplitLine(text, budget, !keepSpaces)
		line := prefix + u.paint(head, role)
		if !keepSpaces {
			line = strings.TrimRight(line, " ")
		}
		if _, err := fmt.Fprintln(u.out, line); err != nil {
			return err
		}
		if tail == "" {
			return nil
		}
		prefix, text = continuation, tail
	}
}

func stripUIStyle(s string) string {
	for _, style := range cliStyles {
		if style != "" {
			s = strings.ReplaceAll(s, style, "")
		}
	}
	return strings.ReplaceAll(s, sgrReset, "")
}
