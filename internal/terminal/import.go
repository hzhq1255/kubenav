package terminal

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/import"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) importOptions() importcmd.Options {
	var u view.UI
	return importcmd.Options{
		Planner: a.importer, Lang: a.lang, Source: a.sourcePrompt,
		Collect: a.collectCLIImport, Form: a.form, Confirm: a.console.confirm,
		Preview: func(source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) error {
			var output *view.PreviewWriter
			u, output = view.NewPreview(a.console.out, a.lang)
			writeCLIImportPreview(u, source, items, problems)
			return output.Check()
		},
		Note: func(text string, role presentation.Role) error { return u.Note(text, role) },
	}
}

func writeCLIImportPreview(u view.UI, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) {
	tr := u.Lang.Text
	title := "Import preview"
	if interaction.OnlyRefreshItems(items) {
		title = "Refresh preview"
		source = importing.ImportSource{}
	}
	u.Heading(tr(title))
	u.Fields(presentation.Indent, interaction.Field("Target", tr("Active library")))
	switch source.Kind {
	case importing.LocalFile:
		u.Fields(presentation.Indent, interaction.Field("Local kubeconfig file", source.Locator))
	case importing.LegacyFiles:
		u.Note(tr("Legacy ~/.kube/config-* files"), presentation.Plain)
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		u.Fields(presentation.Indent, interaction.Field("SSH host", source.Locator), interaction.Field("Source path", path))
	}
	writeItem := func(item importing.ImportItem) {
		role := presentation.Plain
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			role = presentation.Focus
		}
		u.Result(interaction.ImportActionLabel(item.Action), item.Metadata.Name, role)
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshPreview(u.Lang, item)
			u.Fields(presentation.Indent, fields...)
			for _, note := range notes {
				u.Note(note, presentation.Plain)
			}
			return
		}
		reason := tr(interaction.ImportReasonLabel(item.Reason))
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fields := []interaction.DetailField{interaction.Field("Context", item.Context), interaction.Field("API Server", item.Server), interaction.Field("Reason", reason)}
		if item.Action == importing.ImportAdd {
			for _, f := range []interaction.DetailField{interaction.Field("Group", item.Metadata.Group), interaction.Field("Tags", strings.Join(item.Metadata.Tags, ", ")),
				interaction.Field("Description", item.Metadata.Description)} {
				if f.Value != "" {
					fields = append(fields, f)
				}
			}
		}
		if len(item.Dependencies) > 0 {
			fields = append(fields, interaction.Field("Dependencies", u.Lang.Dependencies(item.Dependencies)))
		}
		u.Fields(presentation.Indent, fields...)
		if item.Action == importing.ImportAdd && item.ExistingServer {
			u.Note(tr("API Server also used by an existing entry"), presentation.Warning)
		}
	}
	fmt.Fprintln(u.Out)
	for _, item := range items {
		writeItem(item)
	}
	for _, problem := range problems {
		u.Result("Invalid", problem.Source, presentation.Warning)
		var fields []interaction.DetailField
		if problem.Context != "" {
			fields = append(fields, interaction.Field("Context", problem.Context))
		}
		fields = append(fields, interaction.Field("Reason", u.Lang.Localize(problem.Err).Error()))
		u.Fields(presentation.Indent, fields...)
	}
}

func (a app) sourcePrompt() (importing.ImportSource, error) {
	u := view.New(a.console.out, a.lang)
	u.Heading(a.lang.Text("Import source"))
	for i, label := range []string{"Local kubeconfig file", "Legacy ~/.kube/config-* files", "SSH host"} {
		fmt.Fprintf(u.Out, "  %d. %s\n", i+1, a.lang.Text(label))
	}
	answer, err := a.console.ask(a.lang.Text("Enter a number (q or Enter to cancel): "))
	if err != nil {
		return importing.ImportSource{}, err
	}
	var kind importing.SourceKind
	switch answer {
	case "1", "local":
		kind = importing.LocalFile
	case "2", "legacy":
		kind = importing.LegacyFiles
	case "3", "ssh":
		kind = importing.SSHHost
	case "", "q":
		return importing.ImportSource{}, interaction.ErrCancelled
	default:
		return importing.ImportSource{}, errors.New("unknown source")
	}
	ask := a.console.ask
	if kind == importing.LocalFile {
		ask = a.askLocalImportPath
	}
	return interaction.ReadImportSource(kind, a.lang, ask)
}

type contextOption struct {
	name, detail string
	current      bool
}

func importContextOptions(lang locale.Language, contexts []importing.SourceContext) []contextOption {
	options := make([]contextOption, 0, len(contexts))
	for _, context := range contexts {
		details := context.Details
		label := strings.Join([]string{details.User, details.Server, details.Namespace}, " | ")
		if context.Problem != nil {
			label = lang.Text("invalid:") + " " + lang.Localize(context.Problem).Error()
		}
		options = append(options, contextOption{context.Name, label, context.Current})
	}
	return options
}

func (a app) chooseContexts(source string, contexts []importing.SourceContext) ([]string, error) {
	u := view.New(a.console.out, a.lang)
	u.Heading(a.lang.Text("Select contexts"))
	u.Fields(presentation.Indent, interaction.Field("Source", source))
	defaultChoice := ""
	var names []string
	for i, option := range contexts {
		mark := ""
		if option.Current {
			mark = " *"
			defaultChoice = strconv.Itoa(i + 1)
		}
		u.Heading(fmt.Sprintf("%d. %s%s", i+1, presentation.Display(option.Name), mark))
		if option.Problem != nil {
			u.Fields(presentation.Indent, interaction.DetailField{Label: "Problem", Value: a.lang.Localize(option.Problem).Error(), Role: presentation.Warning})
		} else {
			u.Fields(presentation.Indent, interaction.Field("API Server", option.Details.Server),
				interaction.Field("User", option.Details.User), interaction.Field("Namespace", interaction.NamespaceLabel(a.lang, option.Details.Namespace, option.Details.NamespaceImplicit)))
		}
		names = append(names, option.Name)
	}
	if defaultChoice != "" {
		u.Note(a.lang.Text("* = source current context"), presentation.Plain)
	}
	answer, err := a.console.ask(fmt.Sprintf(a.lang.Text("Contexts (comma-separated numbers, all, q; default %s): "), defaultChoice))
	if err != nil {
		return nil, err
	}
	if answer == "" {
		answer = defaultChoice
	}
	switch answer {
	case "all", "a":
		return names, nil
	case "", "q":
		return nil, interaction.ErrCancelled
	}
	var chosen []string
	for _, part := range strings.Split(answer, ",") {
		number, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || number < 1 || number > len(names) {
			return nil, errors.New("invalid context selection")
		}
		if !slices.Contains(chosen, names[number-1]) {
			chosen = append(chosen, names[number-1])
		}
	}
	return chosen, nil
}
