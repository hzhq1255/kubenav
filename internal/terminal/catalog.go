package terminal

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/spf13/cobra"
)

func (a app) list(query, group, probeStatus string) error {
	rows, err := a.directory.Catalog()
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		newCLIUI(a.out, a.lang).note(a.lang.text("The library is empty. Add an entry with kubenav import."), uiPlain)
		return nil
	}
	writeCatalogList(a.out, a.lang, a.environment.DefaultID(),
		directory.Filter(rows, query, group, a.lang.canonicalProbeStatus(probeStatus)))
	return nil
}

func (a app) choose(query string) (directory.Item, error) {
	return a.chooseWithTitle(query, "Choose a context")
}

func (a app) chooseWithTitle(query, title string) (directory.Item, error) {
	rows, err := a.directory.Catalog()
	if err != nil {
		return directory.Item{}, err
	}
	if len(rows) == 0 {
		return directory.Item{}, errors.New("The library is empty. Add an entry with kubenav import.")
	}
	rows = directory.Candidates(rows, query)
	if query != "" && len(rows) == 1 {
		return rows[0], nil
	}
	if len(rows) == 0 {
		return directory.Item{}, errors.New("no matching entries")
	}
	if a.fullScreenSelector() {
		item, err := a.chooseOnScreen(nil, rows, title)
		if !errors.Is(err, errSelectorUnavailable) {
			return item, err
		}
	}
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.text(title))
	if query != "" {
		u.note(a.lang.text("Ambiguous match; choose a number or enter an ID."), uiPlain)
	}
	defaultID := a.environment.DefaultID()
	marked := false
	counts := make(map[string]int, len(rows))
	for _, item := range rows {
		counts[display(item.Name)]++
	}
	writeOption := func(i int, item directory.Item) {
		header := fmt.Sprintf("%d. %s", i, display(item.Name))
		if currentMark(item.ID, defaultID) != "" {
			header += " *"
			marked = true
		}
		u.heading(header)
		fields := []detailField{field("API Server", item.Server)}
		if counts[display(item.Name)] > 1 || item.Context != "" {
			fields = append(fields, field("Context", item.Context))
		}
		if counts[display(item.Name)] > 1 {
			fields = append(fields, field("User", item.User), field("Namespace", selectorNamespace(item, a.lang)))
		}
		if item.Group != "" {
			fields = append(fields, field("Group", item.Group))
		}
		if len(item.Tags) != 0 {
			fields = append(fields, field("Tags", strings.Join(item.Tags, ", ")))
		}
		u.fields(uiIndent, fields...)
	}
	numbers := make(map[string]int, len(rows))
	for i, item := range rows {
		numbers[item.ID] = i + 1
		writeOption(i+1, item)
	}
	if marked {
		u.note(a.lang.text("* = global default"), uiPlain)
	}
	for {
		answer, err := a.console.ask(a.lang.text("Choose number or ID (/search, q to cancel): "))
		if err != nil {
			return directory.Item{}, err
		}
		if answer == "" || answer == "q" {
			return directory.Item{}, errCancelled
		}
		if strings.HasPrefix(answer, "/") {
			matches := directory.Filter(rows, answer[1:], "", "")
			if len(matches) == 0 {
				u.note(a.lang.text("No matching contexts"), uiPlain)
			}
			for _, item := range matches {
				writeOption(numbers[item.ID], item)
			}
			continue
		}
		for _, item := range rows {
			if item.ID == answer {
				return item, nil
			}
		}
		if index, err := strconv.Atoi(answer); err == nil && index >= 1 && index <= len(rows) {
			return rows[index-1], nil
		}
		return directory.Item{}, errors.New("invalid selection")
	}
}

func selectorNamespace(item directory.Item, lang language) string {
	return namespaceLabel(lang, item.Namespace, item.NamespaceImplicit)
}

func (a app) show(query string) error {
	item, err := a.choose(query)
	if err != nil {
		return err
	}
	groups := entryDetails(a.lang, item, a.environment.DefaultID(), a.directory.ConfigPath(item.ID))
	newCLIUI(a.out, a.lang).detail(item.Name, groups...)
	return nil
}

func entryDetails(lang language, item directory.Item, defaultID, path string) [][]detailField {
	defaultState := "no"
	if currentMark(item.ID, defaultID) != "" {
		defaultState = "yes"
	}
	source := item.Source.Locator
	if item.Source.Path != "" {
		source += ":" + item.Source.Path
	}
	config := []detailField{field("Source type", lang.text(item.Source.Kind)), field("Source", source), field("Config file", path)}
	if item.ConfigProblem != nil {
		config = append(config, detailField{"Config problem", lang.localize(item.ConfigProblem).Error(), uiFailure})
	}
	if len(item.Dependencies) > 0 {
		config = append(config, field("Dependencies", lang.dependencies(item.Dependencies)))
	}
	status := item.Probe.Status
	if status == "" {
		status = "not probed"
	}
	history := []detailField{{"Last probe", lang.text(status), serviceRole(status)}}
	if item.Probe.Version != "" {
		history = append(history, field("Kubernetes version (last)", item.Probe.Version))
	}
	if !item.Probe.Time.IsZero() {
		history = append(history, field("Last probed", item.Probe.Time.Format("2006-01-02 15:04:05 MST")))
	}
	return [][]detailField{
		{field("ID", item.ID), field("Global default", lang.text(defaultState)), field("Group", item.Group),
			field("Tags", strings.Join(item.Tags, ", ")), field("Description", item.Description)},
		{field("Context", item.Context), field("User", item.User), field("Cluster", item.Cluster),
			field("Namespace", selectorNamespace(item, lang)), field("API Server", item.Server)},
		config, history,
	}
}

// 暂保留原 TUI 详情布局；后续阶段直接接入字段模型。
func (a app) writeDetails(out io.Writer, item directory.Item) {
	tr := a.lang.text
	source := item.Source.Locator
	if item.Source.Path != "" {
		source += ":" + item.Source.Path
	}
	fmt.Fprintf(out, tr("Cluster: %s\nDescription: %s\nSource: %s %s\nConfig: %s\n"),
		display(item.Cluster), display(item.Description), display(tr(item.Source.Kind)), display(source), display(a.directory.ConfigPath(item.ID)))
	if item.ConfigProblem != nil {
		fmt.Fprintln(out, tr("Config problem:"), display(tr(item.ConfigProblem.Error())))
	}
	if !item.Probe.Time.IsZero() {
		fmt.Fprintln(out, tr("Last probed:"), item.Probe.Time.Format("2006-01-02 15:04:05 MST"))
	}
	if len(item.Dependencies) > 0 {
		fmt.Fprintln(out, tr("Dependencies:"), a.lang.dependencies(item.Dependencies))
	}
	if a.environment.DefaultID() == item.ID {
		fmt.Fprintln(out, tr("Global default: yes"))
	}
}

func (a app) edit(query string) error {
	item, err := a.choose(query)
	if err != nil {
		return err
	}
	return a.editItem(item)
}

func (a app) editItem(item directory.Item) error {
	entries, err := a.directory.Entries()
	if err != nil {
		return err
	}
	var values suggestions
	for _, entry := range entries {
		values.add(entry.Metadata())
	}
	edited := item.Entry.Metadata()
	if err := a.form(item.Context, &edited, values); err != nil {
		return err
	}
	u := newCLIUI(a.console.out, a.lang)
	original := item.Entry
	updated := original
	updated.SetMetadata(edited)
	changed := !original.SameMetadata(updated)
	if !a.tuiAdapter() {
		u.heading(a.lang.text("Edit preview"))
		u.fields(uiIndent, field("Name", item.Name), field("ID", item.ID))
		if changed {
			u.fields(uiIndent, metadataChanges(a.lang, u.blank(), original.Metadata(), edited)...)
		} else {
			u.fields(uiIndent, field("Changes", a.lang.text("None")))
		}
	}
	prompt := fmt.Sprintf(a.lang.text("Save management info for %s?"), display(item.ID))
	if !a.tuiAdapter() {
		prompt = a.lang.text("Save this entry's management info?")
	}
	if err := a.console.confirm(prompt); err != nil {
		return err
	}
	if err := a.directory.Edit(item.Entry, edited); err != nil {
		return err
	}
	if !a.tuiAdapter() {
		result := newCLIUI(a.out, a.lang)
		if changed {
			result.result("Management info saved", edited.Name, uiSuccess)
		} else {
			result.note(a.lang.text("No changes to management info."), uiPlain)
		}
	}
	return nil
}

func (a app) newListCommand() *cobra.Command {
	return flagCommand("ls [QUERY]", "List, search and filter managed contexts", func(fs *flag.FlagSet) func([]string) error {
		group := fs.String("group", "", "Filter by group")
		probeStatus := fs.String("status", "", "Filter by status")
		return func(args []string) error {
			return a.list(strings.Join(args, " "), *group, *probeStatus)
		}
	})
}

func (a app) newShowCommand() *cobra.Command {
	return exactCommand("show [NAME|ID]", "Show config details", func(args []string) error {
		if len(args) > 1 {
			return flagSyntax
		}
		return a.show(strings.Join(args, ""))
	})
}

func (a app) newEditCommand() *cobra.Command {
	return exactCommand("edit [NAME|ID]", "Edit management info", func(args []string) error {
		if len(args) > 1 {
			return flagSyntax
		}
		return a.edit(strings.Join(args, ""))
	})
}
