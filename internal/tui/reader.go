package tui

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func (u *terminalUI) detailDocument(title string, sections []string, groups [][]interaction.DetailField) tuiDocument {
	doc := tuiFields("◇ " + title)
	for i, group := range groups {
		if len(group) > 0 {
			doc = append(doc, tuiSection{number: i + 1, title: u.backend.Lang.Text(sections[i]), fields: group})
		}
	}
	return doc
}

func (u *terminalUI) sectionHeading(section tuiSection, width int) string {
	number := fmt.Sprintf("%02d  ", section.number)
	return u.theme.tone(presentation.GroupColor, "[::b]"+number+"[::-]") +
		u.theme.paint(section.title, presentation.Heading) + u.theme.labelRule(number+section.title, width)
}

func (u *terminalUI) detailLines(fields []interaction.DetailField, width int) []string {
	var lines []string
	for _, f := range fields {
		label := u.label(f.Label)
		prefix := "  " + u.theme.tone(presentation.GroupColor, tview.Escape(label))
		room := width - 2 - render.Width(label)
		if render.Width(label) > min(width/3, width-26) {
			lines = append(lines, "  "+u.theme.tone(presentation.GroupColor, tview.Escape(strings.TrimSpace(label))))
			prefix, room = "    ", width-4
		}
		value := presentation.Display(orDash(f.Value))
		for {
			part, rest := render.SplitLine(value, max(2, room), false)
			lines = append(lines, prefix+u.theme.paint(part, interaction.DetailRole(f)))
			if rest == "" {
				break
			}
			value, prefix, room = rest, "    ", width-4
		}
	}
	return lines
}

func (u *terminalUI) helpText(doc tuiDocument, width int) string {
	column := func(sections tuiDocument, w int) []string {
		var lines []string
		for _, s := range sections {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, u.sectionHeading(s, w))
			keys := 0
			for _, f := range s.fields {
				keys = max(keys, render.Width(f.Label))
			}
			for _, f := range s.fields {
				key := "  " + u.theme.key(" "+f.Label+" ")
				gap := keys - render.Width(f.Label) + 2
				indent := keys + 6
				if w-indent < 16 {
					lines = append(lines, key)
					key, gap, indent = "", 4, 4
				}
				for _, line := range presentation.Wrap(f.Value, w-indent) {
					lines = append(lines, key+strings.Repeat(" ", gap)+u.theme.paint(line, presentation.Plain))
					key, gap = "", indent
				}
			}
			for _, note := range s.notes {
				for _, line := range presentation.Wrap(note.Text, w-2) {
					lines = append(lines, "  "+u.theme.tone(presentation.DefaultColor, tview.Escape(line)))
				}
			}
		}
		return lines
	}
	if width < 104 {
		return strings.Join(column(doc, width), "\n")
	}
	w := (width - 4) / 2
	mid := (len(doc) + 1) / 2
	var lines []string
	for i := 0; i < mid; i++ {
		if i > 0 {
			lines = append(lines, "")
		}
		left := column(doc[i:i+1], w)
		right := column(doc[mid+i:min(len(doc), mid+i+1)], w)
		row := make([]string, max(len(left), len(right)))
		copy(row, left)
		for j, line := range right {
			row[j] += strings.Repeat(" ", max(4, w+4-tview.TaggedStringWidth(row[j]))) + line
		}
		lines = append(lines, row...)
	}
	return strings.Join(lines, "\n")
}
