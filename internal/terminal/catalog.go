package terminal

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) list(filter environment.Filter, output string) error {
	format, err := parseCatalogOutput(output)
	if err != nil {
		return err
	}
	rows, err := a.directory.Catalog()
	if err != nil {
		return err
	}
	if format != catalogOutputTable {
		return writeCatalogMachine(a.out, filter.Apply(rows), a.environment.DefaultID(),
			a.directory.ConfigPath, format)
	}
	if len(rows) == 0 {
		newCLIUI(a.out, a.lang).note(a.lang.Text("The library is empty. Add an entry with kubenav import."), presentation.Plain)
		return nil
	}
	writeCatalogList(a.out, a.lang, a.environment.DefaultID(), filter.Apply(rows))
	return nil
}

func (a app) choose(query string) (environment.Item, error) {
	return a.chooseWithTitle(query, "Choose a context")
}

func (a app) chooseWithTitle(query, title string) (environment.Item, error) {
	rows, err := a.directory.Catalog()
	if err != nil {
		return environment.Item{}, err
	}
	return a.chooseFrom(rows, query, title)
}

func (a app) chooseFrom(rows []environment.Item, query, title string) (environment.Item, error) {
	item, _, err := a.selectEntry(rows, query, title)
	return item, err
}

func (a app) chooseTarget(query, title string) (activation.SwitchTarget, error) {
	rows, err := a.directory.Catalog()
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	item, viewed, err := a.selectEntry(rows, query, title)
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	if viewed {
		return activation.ViewedTarget(item.ID, item.Name, item.ViewedDigest), nil
	}
	return activation.SwitchTarget{ID: item.ID}, nil
}

// 只有确实展示过候选的交互才需要在写入时复核所见版本。
func (a app) selectEntry(rows []environment.Item, query, title string) (item environment.Item, viewed bool, err error) {
	if len(rows) == 0 {
		return environment.Item{}, false, errors.New("The library is empty. Add an entry with kubenav import.")
	}
	rows = environment.Candidates(rows, query)
	if query != "" && len(rows) == 1 {
		return rows[0], false, nil
	}
	if len(rows) == 0 {
		return environment.Item{}, false, errors.New("no matching entries")
	}
	item, err = a.chooseMenu(rows, query, title)
	return item, true, err
}

func (a app) chooseMenu(rows []environment.Item, query, title string) (environment.Item, error) {
	if a.fullScreenSelector() {
		item, err := a.chooseOnScreen(nil, rows, title)
		if !errors.Is(err, errSelectorUnavailable) {
			return item, err
		}
	}
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.Text(title))
	if query != "" {
		u.note(a.lang.Text("Ambiguous match; choose a number or enter an ID."), presentation.Plain)
	}
	defaultID := a.environment.DefaultID()
	counts := make(map[string]int, len(rows))
	for _, item := range rows {
		counts[presentation.Display(item.Name)]++
	}
	writeOption := func(i int, item environment.Item) {
		header := fmt.Sprintf("%d. ", i)
		if currentMark(item.ID, defaultID) != "" {
			header += "* "
		}
		u.heading(header + presentation.Display(item.Name))
		fields := []detailField{field("API Server", selectorServer(item))}
		if counts[presentation.Display(item.Name)] > 1 || item.Context != "" {
			fields = append(fields, field("Context", item.Context))
		}
		if counts[presentation.Display(item.Name)] > 1 {
			fields = append(fields, field("Namespace", selectorNamespace(item, a.lang)), field("User", item.User))
		}
		if status := selectorStatus(item, a.lang); status != "" {
			fields = append(fields, detailField{"Status", status, presentation.Failure})
		}
		if item.Group != "" {
			fields = append(fields, field("Group", item.Group))
		}
		if len(item.Tags) != 0 {
			fields = append(fields, field("Tags", strings.Join(item.Tags, ", ")))
		}
		u.fields(presentation.Indent, fields...)
	}
	visible := make([]bool, len(rows))
	render := func(query string) bool {
		words := selectorWords(query)
		count, marked := 0, false
		for i, item := range rows {
			visible[i] = selectorMatches(item, words)
			if visible[i] {
				writeOption(i+1, item)
				count++
				marked = marked || currentMark(item.ID, defaultID) != ""
			}
		}
		if count == 0 {
			u.note(a.lang.Text("No matching contexts. Try /keywords, / to clear, or q to cancel."), presentation.Plain)
		} else {
			info := fmt.Sprintf(a.lang.Text("Matches: %d"), count)
			if marked {
				info += "  ·  " + a.lang.Text("* = global default")
			}
			u.note(info, presentation.Plain)
		}
		return count > 0
	}
	hasOptions := render("")
	u.note(a.lang.Text("Numbers select shown entries only. A full ID ignores the menu filter."), presentation.Plain)
	for {
		prompt := "Number or full ID (/ search, q or Enter cancel): "
		if !hasOptions {
			prompt = "Full ID (/ search, q or Enter cancel): "
		}
		answer, err := a.console.ask(a.lang.Text(prompt))
		if err != nil {
			return environment.Item{}, err
		}
		if answer == "" || answer == "q" {
			return environment.Item{}, errCancelled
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
		if !a.terminal {
			return environment.Item{}, errors.New("invalid selection")
		}
		u.note(a.lang.Text("Invalid selection. Use a shown number or a full ID."), presentation.Plain)
	}
}

func selectorNamespace(item environment.Item, lang locale.Language) string {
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

func entryDetails(lang locale.Language, item environment.Item, defaultID, path string) [][]detailField {
	defaultState := "no"
	if currentMark(item.ID, defaultID) != "" {
		defaultState = "yes"
	}
	source := item.Source.Locator
	if item.Source.Path != "" {
		source += ":" + item.Source.Path
	}
	config := []detailField{field("Source type", lang.Text(item.Source.Kind)), field("Source", source), field("Config file", path)}
	if item.ConfigProblem != nil {
		config = append(config, detailField{"Config problem", lang.Localize(item.ConfigProblem).Error(), presentation.Failure})
	}
	if len(item.Dependencies) > 0 {
		config = append(config, field("Dependencies", lang.Dependencies(item.Dependencies)))
	}
	return [][]detailField{
		{field("ID", item.ID), field("Global default", lang.Text(defaultState)), field("Group", item.Group),
			field("Tags", strings.Join(item.Tags, ", ")), field("Description", item.Description)},
		{field("Context", item.Context), field("User", item.User), field("Cluster", item.Cluster),
			field("Namespace", selectorNamespace(item, lang)), field("API Server", item.Server)},
		config, probeHistoryFields(lang, item.Probe),
	}
}

func probeHistoryFields(lang locale.Language, probe model.Probe) []detailField {
	status := probe.Status
	if status == "" {
		status = "not probed"
	}
	history := []detailField{{"Last probe", lang.Text(status), serviceRole(status)}}
	if probe.Version != "" {
		history = append(history, field("Kubernetes version (last)", probe.Version))
	}
	if !probe.Time.IsZero() {
		history = append(history, field("Last probed", probe.Time.Format("2006-01-02 15:04:05 MST")))
	}
	return history
}

// 暂保留原 TUI 详情布局；后续阶段直接接入字段模型。
func (a app) writeDetails(out io.Writer, item environment.Item) {
	tr := a.lang.Text
	source := item.Source.Locator
	if item.Source.Path != "" {
		source += ":" + item.Source.Path
	}
	fmt.Fprintf(out, tr("Cluster: %s\nDescription: %s\nSource: %s %s\nConfig: %s\n"),
		presentation.Display(item.Cluster), presentation.Display(item.Description), presentation.Display(tr(item.Source.Kind)), presentation.Display(source), presentation.Display(a.directory.ConfigPath(item.ID)))
	if item.ConfigProblem != nil {
		fmt.Fprintln(out, tr("Config problem:"), presentation.Display(tr(item.ConfigProblem.Error())))
	}
	if !item.Probe.Time.IsZero() {
		fmt.Fprintln(out, tr("Last probed:"), item.Probe.Time.Format("2006-01-02 15:04:05 MST"))
	}
	if len(item.Dependencies) > 0 {
		fmt.Fprintln(out, tr("Dependencies:"), a.lang.Dependencies(item.Dependencies))
	}
	if a.environment.DefaultID() == item.ID {
		fmt.Fprintln(out, tr("Global default: yes"))
	}
}

func (a app) edit(query string) error {
	item, err := a.chooseWithTitle(query, "Choose a context to edit")
	if err != nil {
		return err
	}
	return a.editItem(item)
}

func (a app) editItem(item environment.Item) error {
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
	u, output := newPreviewUI(a.console.out, a.lang)
	original := item.Entry
	updated := original
	updated.SetMetadata(edited)
	changed := !original.SameMetadata(updated)
	u.heading(a.lang.Text("Edit preview"))
	u.fields(presentation.Indent, field("Name", item.Name), field("ID", item.ID))
	if changed {
		u.fields(presentation.Indent, metadataChanges(a.lang, u.blank(), original.Metadata(), edited)...)
	} else {
		u.fields(presentation.Indent, field("Changes", a.lang.Text("None")))
	}
	if err := output.check(); err != nil {
		return err
	}
	if err := a.console.confirm(a.lang.Text("Save this entry's management info?")); err != nil {
		return err
	}
	if err := a.directory.Edit(item.Entry, edited); err != nil {
		return err
	}
	result := newCLIUI(a.out, a.lang)
	if changed {
		result.result("Management info saved", edited.Name, presentation.Success)
	} else {
		result.note(a.lang.Text("No changes to management info."), presentation.Plain)
	}
	return nil
}

func (a app) newListCommand() *cobra.Command {
	var output string
	var tags tagList
	cmd := flagCommand("ls [QUERY]", "List, search and filter managed contexts", func(fs *flag.FlagSet) func([]string) error {
		group := fs.String("group", "", "Filter by exact group")
		probeStatus := fs.String("status", "", "Filter by exact probe status")
		namespace := fs.String("namespace", "", "Filter by exact namespace")
		context := fs.String("context", "", "Filter by exact context")
		fs.Var(&tags, "tag", "Filter by tag (repeatable, comma-separated values are ANDed)")
		return func(args []string) error {
			return a.list(environment.Filter{
				Query:     strings.Join(args, " "),
				Group:     *group,
				Status:    a.lang.CanonicalProbeStatus(*probeStatus),
				Namespace: *namespace,
				Context:   *context,
				Tags:      tags,
			}, output)
		}
	})
	cmd.Flags().StringVarP(&output, "output", "o", "table", "Output format: table, json or yaml")
	return cmd
}

type tagList []string

func (t *tagList) String() string { return strings.Join(*t, ",") }

func (t *tagList) Set(value string) error {
	*t = append(*t, parseTags(value)...)
	return nil
}

func (a app) newShowCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "show [NAME|ID]", Short: "Show config details"}
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			return flagSyntax
		}
		if cmd.Flags().Changed("output") {
			format, err := parseCatalogOutput(*output)
			if err != nil || format == catalogOutputTable || len(args) != 1 {
				return flagSyntax
			}
			id, err := a.exact(args[0])
			if err != nil {
				return err
			}
			item, err := a.directory.Item(id)
			if err != nil {
				return err
			}
			return writeMachine(a.out, catalogObjects([]environment.Item{item}, a.environment.DefaultID(), a.directory.ConfigPath)[0], format)
		}
		return a.show(strings.Join(args, ""))
	}
	return cmd
}

func (a app) newEditCommand() *cobra.Command {
	return exactCommand("edit [NAME|ID]", "Edit management info", func(args []string) error {
		if len(args) > 1 {
			return flagSyntax
		}
		return a.edit(strings.Join(args, ""))
	})
}
