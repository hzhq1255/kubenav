package terminal

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type names []string

func (n *names) String() string { return strings.Join(*n, ", ") }

func (n *names) Set(value string) error {
	*n = append(*n, value)
	return nil
}

type importRequest struct {
	source      importing.ImportSource
	metadata    model.Metadata
	contexts    names
	all, noEdit bool
	refresh     bool
}

func (a app) newImportCommand() *cobra.Command {
	return cli.FlagCommand("import [FILE]", "Select contexts, edit, preview, confirm", func(fs *flag.FlagSet) func([]string) error {
		var request importRequest
		legacy := fs.Bool("legacy", false, "Read old ~/.kube/config-* files")
		host := fs.String("ssh", "", "OpenSSH handles host trust and authentication; prompts require a TTY")
		fs.StringVar(&request.source.Path, "remote-path", "", "Remote kubeconfig path (requires --ssh)")
		fs.BoolVar(&request.refresh, "refresh", false, "Refresh matching source and context in place")
		fs.BoolVar(&request.all, "all-contexts", false, "Import all contexts")
		fs.BoolVar(&request.noEdit, "no-edit", false, "Use initial metadata without editing; still confirm")
		fs.Var(&request.contexts, "context", "Select a context by name (repeatable)")
		fs.StringVar(&request.metadata.Name, "name", "", "Initial display name")
		fs.StringVar(&request.metadata.Group, "group", "", "Initial group")
		tags := fs.String("tags", "", "Comma-separated initial tags")
		fs.StringVar(&request.metadata.Description, "description", "", "Initial description")
		return func(args []string) error {
			if len(args) > 1 || (*legacy && (*host != "" || len(args) > 0)) ||
				(*host != "" && len(args) > 0) || (request.source.Path != "" && *host == "") ||
				(request.all && len(request.contexts) > 0) {
				return cli.ErrSyntax
			}
			switch {
			case *legacy:
				request.source.Kind = importing.LegacyFiles
			case *host != "":
				request.source.Kind, request.source.Locator = importing.SSHHost, *host
			case len(args) > 0 && args[0] != "":
				request.source.Kind, request.source.Locator = importing.LocalFile, args[0]
			}
			request.metadata.Tags = interaction.ParseTags(*tags)
			return a.runImport(request)
		}
	})
}

func (a app) runImport(request importRequest) error {
	if request.source.Kind == "" {
		source, err := a.sourcePrompt()
		if err != nil {
			return err
		}
		request.source = source
	}
	draft, problems, err := a.collectCLIImport(request)
	if errors.Is(err, context.Canceled) {
		return interaction.ErrCancelled
	}
	if err != nil {
		return err
	}
	plan, existing, err := a.importer.PlanImport(draft, request.refresh)
	if err != nil {
		return err
	}
	tr := a.lang.Text
	if !request.noEdit {
		if err := interaction.EditImport(plan, existing, a.form); err != nil {
			return err
		}
	}
	items := plan.Items()
	u, output := newPreviewUI(a.console.out, a.lang)
	writeCLIImportPreview(u, request.source, items, problems)
	if output.err != nil {
		return errors.New("cannot display import preview")
	}
	if !plan.HasChanges() {
		if len(problems) > 0 {
			return errors.New("no valid changes to import")
		}
		u.note(tr("No changes to write."), presentation.Plain)
		return nil
	}
	if err := a.console.confirm(tr("Write the previewed changes?")); err != nil {
		return err
	}
	committed, err := plan.Commit()
	if err == nil {
		count := len(committed.IDs)
		if skipped := len(items) + len(problems) - count; skipped > 0 {
			u.note(fmt.Sprintf(tr("Saved %d entries; %d not written (see preview)."), count, skipped), presentation.Warning)
		} else {
			u.note(strings.TrimSuffix(fmt.Sprintf(tr("Saved %d entries.\n"), count), "\n"), presentation.Success)
		}
	}
	return err
}

func writeCLIImportPreview(u cliUI, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) {
	tr := u.lang.Text
	title := "Import preview"
	if interaction.OnlyRefreshItems(items) {
		title = "Refresh preview"
		source = importing.ImportSource{}
	}
	u.heading(tr(title))
	u.fields(presentation.Indent, interaction.Field("Target", tr("Active library")))
	switch source.Kind {
	case importing.LocalFile:
		u.fields(presentation.Indent, interaction.Field("Local kubeconfig file", source.Locator))
	case importing.LegacyFiles:
		u.note(tr("Legacy ~/.kube/config-* files"), presentation.Plain)
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		u.fields(presentation.Indent, interaction.Field("SSH host", source.Locator), interaction.Field("Source path", path))
	}
	writeItem := func(item importing.ImportItem) {
		role := presentation.Plain
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			role = presentation.Focus
		}
		u.result(interaction.ImportActionLabel(item.Action), item.Metadata.Name, role)
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshPreview(u.lang, item)
			u.fields(presentation.Indent, fields...)
			for _, note := range notes {
				u.note(note, presentation.Plain)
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
			fields = append(fields, interaction.Field("Dependencies", u.lang.Dependencies(item.Dependencies)))
		}
		u.fields(presentation.Indent, fields...)
		if item.Action == importing.ImportAdd && item.ExistingServer {
			u.note(tr("API Server also used by an existing entry"), presentation.Warning)
		}
	}
	fmt.Fprintln(u.out)
	for _, item := range items {
		writeItem(item)
	}
	for _, problem := range problems {
		u.result("Invalid", problem.Source, presentation.Warning)
		var fields []interaction.DetailField
		if problem.Context != "" {
			fields = append(fields, interaction.Field("Context", problem.Context))
		}
		fields = append(fields, interaction.Field("Reason", u.lang.Localize(problem.Err).Error()))
		u.fields(presentation.Indent, fields...)
	}
}

func (a app) sourcePrompt() (importing.ImportSource, error) {
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Import source"))
	for i, label := range []string{"Local kubeconfig file", "Legacy ~/.kube/config-* files", "SSH host"} {
		fmt.Fprintf(u.out, "  %d. %s\n", i+1, a.lang.Text(label))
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
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Select contexts"))
	u.fields(presentation.Indent, interaction.Field("Source", source))
	defaultChoice := ""
	var names []string
	for i, option := range contexts {
		mark := ""
		if option.Current {
			mark = " *"
			defaultChoice = strconv.Itoa(i + 1)
		}
		u.heading(fmt.Sprintf("%d. %s%s", i+1, presentation.Display(option.Name), mark))
		if option.Problem != nil {
			u.fields(presentation.Indent, interaction.DetailField{Label: "Problem", Value: a.lang.Localize(option.Problem).Error(), Role: presentation.Warning})
		} else {
			u.fields(presentation.Indent, interaction.Field("API Server", option.Details.Server),
				interaction.Field("User", option.Details.User), interaction.Field("Namespace", interaction.NamespaceLabel(a.lang, option.Details.Namespace, option.Details.NamespaceImplicit)))
		}
		names = append(names, option.Name)
	}
	if defaultChoice != "" {
		u.note(a.lang.Text("* = source current context"), presentation.Plain)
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
