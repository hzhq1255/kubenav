package view

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

var cliStyles = [...]string{
	presentation.Heading: sgrBold, presentation.Focus: sgrCyan, presentation.Success: sgrGreen,
	presentation.Warning: sgrYellow, presentation.Failure: sgrRed, presentation.Decoration: sgrDim,
}

type UI struct {
	Out         io.Writer
	Lang        i18n.Language
	Width       int
	Sized, ANSI bool
	Dumb        bool
}

func New(out io.Writer, lang i18n.Language) UI {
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

// Progress 替换当前终端行；传空串只清行。使用同一次 Operation，
// 写入失败后由受检 writer 停止后续输出。
func (u UI) Progress(text string) error {
	if !u.ANSI {
		return nil
	}
	line := "\r\x1b[2K"
	if text != "" {
		count, rest, _ := strings.Cut(presentation.Display(text), "  ")
		line += u.Paint(count, presentation.Heading)
		if rest != "" {
			line += "  " + u.Ink(rest, presentation.Accent)
		}
	}
	_, err := io.WriteString(u.Out, line)
	return err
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

// Line 输出已完成布局的一行，保留空行和列间距。
func (u UI) Line(text string) { fmt.Fprintln(u.Out, text) }

func (u UI) Prompt(prompt string) error {
	prefix := ""
	for u.Sized && render.Width(prompt) >= u.Width {
		head, tail := render.Split(prompt, max(2, u.Width-render.Width(prefix)-1))
		if _, err := fmt.Fprintln(u.Out, prefix+head); err != nil {
			return err
		}
		prefix, prompt = presentation.Indent, tail
	}
	_, err := fmt.Fprint(u.Out, prefix+prompt)
	return err
}

func (u UI) Note(text string, role presentation.Role) error {
	return u.Write("", presentation.Indent, presentation.Display(text), role, true)
}

func (u UI) Result(label, object string, role presentation.Role) error {
	return u.Write(u.Paint(u.Label(label), role)+u.LabelGap(), presentation.Indent, u.Value(object), presentation.Plain, u.Sized)
}

func (u UI) Label(label string) string { return u.Lang.Text(label) + u.Lang.Text(":") }

func (u UI) LabelGap() string {
	if u.Lang == i18n.SimplifiedChinese {
		return ""
	}
	return " "
}

func (u UI) Fields(indent string, fields ...interaction.DetailField) {
	u.fieldsWithVerbatimValues(indent, 0, false, fields...)
}

func (u UI) fieldsWithVerbatimValues(indent string, verbatim int, highlight bool, fields ...interaction.DetailField) {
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
		if highlight {
			f.Role = interaction.DetailRole(f)
		}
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

type Details struct {
	Title         string
	Groups        [][]interaction.DetailField
	Verbatim      int
	VerbatimGroup int
	Sections      []string
}

func PrintDetails(u UI, data Details) {
	u.ReportHeading(data.Title)
	for i, group := range data.Groups {
		if len(group) == 0 {
			continue
		}
		if len(data.Sections) > 0 {
			u.sectionHeading(i+1, u.Lang.Text(data.Sections[i]))
		} else if i > 0 {
			fmt.Fprintln(u.Out)
		}
		verbatim := 0
		if i == data.VerbatimGroup {
			verbatim = data.Verbatim
		}
		u.fieldsWithVerbatimValues(presentation.Indent, verbatim, len(data.Sections) > 0, group...)
	}
}

func (u UI) Detail(title string, groups ...[]interaction.DetailField) {
	u.DetailWithLeadingVerbatimValues(title, 0, groups...)
}

// 首组的前 verbatim 个值按字格折行，不把值中的空格当成排版分隔符。
func (u UI) DetailWithLeadingVerbatimValues(title string, verbatim int, groups ...[]interaction.DetailField) {
	PrintDetails(u, Details{Title: title, Groups: groups, Verbatim: verbatim})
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
		if !keepSpaces {
			head = strings.TrimRight(head, " ")
			if head == "" {
				prefix = strings.TrimRight(prefix, " ")
			}
		}
		line := prefix + u.Paint(head, role)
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
	if u.Sized && !u.Dumb && u.Width < presentation.Narrow && width+2+render.Width(description) <= u.Width {
		u.Line(indent + u.Paint(name, presentation.Focus) + "  " + description)
		return
	}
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
