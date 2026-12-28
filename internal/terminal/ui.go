package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/rivo/uniseg"
)

const (
	uiNarrow = 72
	uiWide   = 112
	uiIndent = "  "
)

type uiRole uint8

const (
	uiPlain uiRole = iota
	uiHeading
	uiFocus
	uiSuccess
	uiWarning
	uiFailure
	uiDecoration
)

var cliStyles = [...]string{
	uiHeading: sgrBold, uiFocus: "\x1b[36m", uiSuccess: sgrGreen,
	uiWarning: sgrYellow, uiFailure: sgrRed, uiDecoration: sgrDim,
}

func serviceRole(status string) uiRole {
	switch status {
	case kube.Available:
		return uiSuccess
	case "", "not probed":
		return uiPlain
	default:
		return uiFailure
	}
}

func identityRole(status string) uiRole {
	switch status {
	case "":
		return uiPlain
	case kube.Verified:
		return uiSuccess
	case kube.Authentication:
		return uiFailure
	default:
		return uiWarning
	}
}

type cliUI struct {
	out         io.Writer
	lang        language
	width       int
	sized, ansi bool
	dumb        bool
}

// 预览由多个独立字段组成。保留首次输出错误，避免未显示完整预览仍进入确认。
type previewWriter struct {
	out io.Writer
	err error
}

func newPreviewUI(out io.Writer, lang language) (cliUI, *previewWriter) {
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

func newCLIUI(out io.Writer, lang language) cliUI {
	width := tableOutputWidth(out)
	return cliUI{out, lang, widthOrDefault(width), width > 0, colorEnabled(out), os.Getenv("TERM") == "dumb"}
}

func widthOrDefault(width int) int {
	if width <= 0 {
		return 80
	}
	return width
}

func plainColors() bool {
	_, disabled := os.LookupEnv("NO_COLOR")
	return disabled || os.Getenv("TERM") == "dumb"
}

func (u cliUI) paint(value string, role uiRole) string {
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
	return display(value)
}

func (u cliUI) clip(value string, width int, middle bool) string {
	ellipsis := "…"
	if u.dumb {
		ellipsis = "..."
	}
	return clipCells(value, width, middle, ellipsis)
}

func (u cliUI) heading(title string) {
	u.write("", "", display(title), uiHeading, u.sized)
}

func (u cliUI) note(text string, role uiRole) error {
	return u.write("", uiIndent, display(text), role, true)
}

func (u cliUI) result(label, object string, role uiRole) error {
	return u.write(u.paint(u.label(label), role)+u.labelGap(), uiIndent, u.value(object), uiPlain, u.sized)
}

func (u cliUI) label(label string) string { return u.lang.text(label) + u.lang.text(":") }

func (u cliUI) labelGap() string {
	if u.lang == simplifiedChinese {
		return ""
	}
	return " "
}

// 字段是视图数据；样式和换行只由各端的渲染器决定。
type detailField struct {
	label, value string
	role         uiRole
}

func field(label, value string) detailField { return detailField{label: label, value: value} }

func namespaceLabel(lang language, namespace string, implicit bool) string {
	if implicit {
		return lang.text("default (implicit)")
	}
	return namespace
}

func (u cliUI) fields(indent string, fields ...detailField) {
	u.fieldsWithVerbatimValues(indent, 0, fields...)
}

func (u cliUI) fieldsWithVerbatimValues(indent string, verbatim int, fields ...detailField) {
	if len(fields) == 0 {
		return
	}
	budget := u.width - cellWidth(indent)
	limit := min(budget/3, budget-26)
	labelWidth := 0
	for _, f := range fields {
		width := cellWidth(u.label(f.label))
		if width <= limit {
			labelWidth = max(labelWidth, width)
		}
	}
	for i, f := range fields {
		label := u.label(f.label)
		width := cellWidth(label)
		value := u.value(f.value)
		keepSpaces := i < verbatim
		switch {
		case width > limit:
			u.write(indent, indent+uiIndent, label, uiPlain, true)
			u.writeValue(indent+uiIndent, indent+uiIndent, value, f.role, u.sized, keepSpaces)
		case u.width < uiWide:
			u.writeValue(indent+label+u.labelGap(), indent+uiIndent, value, f.role, u.sized, keepSpaces)
		default:
			prefix := indent + label + strings.Repeat(" ", labelWidth-width+2)
			u.writeValue(prefix, strings.Repeat(" ", cellWidth(prefix)), value, f.role, u.sized, keepSpaces)
		}
	}
}

func (u cliUI) detail(title string, groups ...[]detailField) {
	u.detailWithLeadingVerbatimValues(title, 0, groups...)
}

// 首组的前 verbatim 个值按字格折行，不把值中的空格当成排版分隔符。
func (u cliUI) detailWithLeadingVerbatimValues(title string, verbatim int, groups ...[]detailField) {
	u.heading(title)
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		if i > 0 {
			fmt.Fprintln(u.out)
		}
		if i == 0 {
			u.fieldsWithVerbatimValues(uiIndent, verbatim, group...)
		} else {
			u.fields(uiIndent, group...)
		}
	}
}

// label 可能已有样式；值始终先净化再排版。管道中的外部值保留完整行。
func (u cliUI) write(prefix, continuation, text string, role uiRole, wrap bool) error {
	return u.writeValue(prefix, continuation, text, role, wrap, false)
}

func (u cliUI) writeValue(prefix, continuation, text string, role uiRole, wrap, keepSpaces bool) error {
	for {
		if !wrap {
			_, err := fmt.Fprintln(u.out, prefix+u.paint(text, role))
			return err
		}
		budget := max(2, u.width-uniseg.StringWidth(stripUIStyle(prefix)))
		head, tail := splitCellLine(text, budget, !keepSpaces)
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

// 优先在空白处折行，不在组合字符或宽字符中间切断。
func splitCells(text string, width int) (string, string) {
	return splitCellLine(text, width, true)
}

func splitCellLine(text string, width int, wordWrap bool) (string, string) {
	if cellWidth(text) <= width {
		return text, ""
	}
	g := uniseg.NewGraphemes(text)
	var end, used, lastSpace int
	for g.Next() {
		if end > 0 && used+g.Width() > width {
			break
		}
		begin, next := g.Positions()
		if wordWrap && begin > 0 && strings.TrimSpace(g.Str()) == "" {
			lastSpace = begin
		}
		end, used = next, used+g.Width()
	}
	if !wordWrap {
		return text[:end], text[end:]
	}
	if lastSpace > 0 {
		end = lastSpace
	}
	return strings.TrimRightFunc(text[:end], unicode.IsSpace), strings.TrimLeftFunc(text[end:], unicode.IsSpace)
}

func clipCells(value string, width int, middle bool, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	total := cellWidth(value)
	if total <= width {
		return value
	}
	if width < cellWidth(ellipsis) {
		return strings.Repeat(".", width)
	}
	startWidth, endWidth := width-cellWidth(ellipsis), 0
	if middle {
		endWidth = startWidth / 3
		startWidth -= endWidth
	}
	start, end, seen := 0, len(value), 0
	g := uniseg.NewGraphemes(value)
	for g.Next() {
		seen += g.Width()
		_, pos := g.Positions()
		if seen <= startWidth {
			start = pos
			continue
		}
		if !middle || total-seen <= endWidth {
			if middle {
				end = pos
			}
			break
		}
	}
	return value[:start] + ellipsis + value[end:]
}
