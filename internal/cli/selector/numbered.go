package selector

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func chooseNumbered(c console.Console, terminal bool, readDefaultID func() string, rows []environment.Item, query, title string) (environment.Item, error) {
	u := c.Message()
	u.Heading(c.Lang.Text(title))
	if query != "" {
		u.Note(c.Lang.Text("Ambiguous match; choose a number or enter an ID."), presentation.Plain)
	}
	defaultID := readDefaultID()
	counts := make(map[string]int, len(rows))
	for _, item := range rows {
		counts[presentation.Display(item.Name)]++
	}
	writeOption := func(i int, item environment.Item) {
		header := fmt.Sprintf("%d. ", i)
		if interaction.CurrentMark(item.ID, defaultID) != "" {
			header += "* "
		}
		u.Heading(header + presentation.Display(item.Name))
		fields := []interaction.DetailField{interaction.Field("API Server", server(item))}
		if counts[presentation.Display(item.Name)] > 1 || item.Context != "" {
			fields = append(fields, interaction.Field("Context", item.Context))
		}
		if counts[presentation.Display(item.Name)] > 1 {
			fields = append(fields, interaction.Field("Namespace", interaction.SelectorNamespace(item, c.Lang)), interaction.Field("User", item.User))
		}
		if label := status(item, c.Lang); label != "" {
			fields = append(fields, interaction.DetailField{Label: "Status", Value: label, Role: presentation.Failure})
		}
		if item.Group != "" {
			fields = append(fields, interaction.Field("Group", item.Group))
		}
		if len(item.Tags) != 0 {
			fields = append(fields, interaction.Field("Tags", strings.Join(item.Tags, ", ")))
		}
		u.Fields(presentation.Indent, fields...)
	}
	visible := make([]bool, len(rows))
	render := func(query string) bool {
		words := words(query)
		count, marked := 0, false
		for i, item := range rows {
			visible[i] = matches(item, words)
			if visible[i] {
				writeOption(i+1, item)
				count++
				marked = marked || interaction.CurrentMark(item.ID, defaultID) != ""
			}
		}
		if count == 0 {
			u.Note(c.Lang.Text("No matching contexts. Try /keywords, / to clear, or q to cancel."), presentation.Plain)
		} else {
			info := fmt.Sprintf(c.Lang.Text("Matches: %d"), count)
			if marked {
				info += "  ·  " + c.Lang.Text("* = global default")
			}
			u.Note(info, presentation.Plain)
		}
		return count > 0
	}
	hasOptions := render("")
	u.Note(c.Lang.Text("Numbers select shown entries only. A full ID ignores the menu filter."), presentation.Plain)
	for {
		if err := u.Err(); err != nil {
			return environment.Item{}, err
		}
		prompt := "Number or full ID (/ search, q or Enter cancel): "
		if !hasOptions {
			prompt = "Full ID (/ search, q or Enter cancel): "
		}
		answer, err := c.Ask(c.Lang.Text(prompt))
		if err != nil {
			return environment.Item{}, err
		}
		if answer == "" || answer == "q" {
			return environment.Item{}, interaction.ErrCancelled
		}
		if strings.HasPrefix(answer, "/") {
			hasOptions = render(answer[1:])
			continue
		}
		for _, item := range rows {
			if item.ID == answer {
				return item, nil
			}
		}
		if index, err := strconv.Atoi(answer); err == nil && index >= 1 && index <= len(rows) && visible[index-1] {
			return rows[index-1], nil
		}
		if !terminal {
			return environment.Item{}, errs.New("invalid selection")
		}
		u.Note(c.Lang.Text("Invalid selection. Use a shown number or a full ID."), presentation.Plain)
	}
}

func chooseNumberedNamespace(c console.Console, candidates activation.NamespaceCandidates) (string, error) {
	current := candidates.Current
	if current == "" {
		current = "default"
	}
	u := c.Message()
	role := presentation.Plain
	if !candidates.Online && candidates.Reason != "" {
		role = presentation.Warning
	}
	hint := namespaceHint(c.Lang, candidates)
	if hint != "" {
		u.Note(hint, role)
	}
	names := candidates.Names
	if len(names) == 0 {
		return "", errs.New("No matching namespaces")
	}
	u.Heading(c.Lang.Text("Choose a namespace"))
	if slices.Contains(names, current) {
		u.Note(c.Lang.Text("* = current namespace"), presentation.Plain)
	}
	for i, name := range names {
		prefix := fmt.Sprintf("%d. %1s ", i+1, interaction.CurrentMark(name, current))
		u.Write(prefix, strings.Repeat(" ", len(prefix)), presentation.Display(name), presentation.Plain, u.Sized)
	}
	if err := u.Err(); err != nil {
		return "", err
	}
	answer, err := c.Ask(c.Lang.Text("Enter a number (q or Enter to cancel): "))
	if err != nil {
		return "", err
	}
	if answer == "" || answer == "q" {
		return "", interaction.ErrCancelled
	}
	number, err := strconv.Atoi(answer)
	if err != nil || number < 1 || number > len(names) {
		return "", errs.New("invalid selection")
	}
	return names[number-1], nil
}
