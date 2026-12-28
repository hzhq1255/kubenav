package terminal

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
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
	return flagCommand("import [FILE]", "Select contexts, edit, preview, confirm", func(fs *flag.FlagSet) func([]string) error {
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
				return flagSyntax
			}
			switch {
			case *legacy:
				request.source.Kind = importing.LegacyFiles
			case *host != "":
				request.source.Kind, request.source.Locator = importing.SSHHost, *host
			case len(args) > 0 && args[0] != "":
				request.source.Kind, request.source.Locator = importing.LocalFile, args[0]
			}
			request.metadata.Tags = parseTags(*tags)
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
		return errCancelled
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
		if err := editImport(plan, existing, a.form); err != nil {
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

type importSelection struct {
	names  []string
	all    bool
	choose func(string, []importing.SourceContext) ([]string, error)
}

type importSourceLister interface {
	ImportSources(importing.ImportSource) ([]importing.Source, error)
}

func collectImport(ctx context.Context, importer importSourceLister, input importing.ImportSource, metadata model.Metadata, selection importSelection) (importing.ImportDraft, []importing.ImportProblem, error) {
	draft := importing.NewImportDraft()
	sources, err := importer.ImportSources(input)
	if err != nil {
		return draft, nil, err
	}
	var problems []importing.ImportProblem
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return draft, nil, err
		}
		opened, err := source.Open(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return draft, nil, ctx.Err()
			}
			if errors.Is(err, context.Canceled) {
				return draft, nil, err
			}
			problems = append(problems, importing.ImportProblem{Source: source.Label(), Err: err})
			continue
		}
		issues, err := selection.add(ctx, draft, opened, source.Label(), metadata)
		if err != nil {
			return draft, nil, err
		}
		problems = append(problems, issues...)
	}
	return draft, problems, ctx.Err()
}

func (selection importSelection) add(ctx context.Context, draft importing.ImportDraft, opened importing.OpenSource, label string, metadata model.Metadata) (problems []importing.ImportProblem, err error) {
	defer func() {
		if closeErr := opened.Close(); closeErr != nil {
			err = closeErr
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	contexts := selection.names
	if len(contexts) == 0 {
		options := opened.Contexts()
		if !selection.all && len(options) > 1 {
			contexts, err = selection.choose(label, options)
			if err != nil {
				return nil, err
			}
		} else {
			for _, option := range options {
				contexts = append(contexts, option.Name)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return draft.Add(ctx, opened, contexts, metadata), nil
}

func editImport(plan importing.ImportPlan, existing []model.Metadata, edit func(string, *model.Metadata, suggestions) error) error {
	var values suggestions
	for _, metadata := range existing {
		values.add(metadata)
	}
	for i, item := range plan.Items() {
		if item.Action != importing.ImportAdd {
			continue
		}
		metadata := item.Metadata
		if err := edit(item.Context, &metadata, values); err != nil {
			return err
		}
		if err := plan.EditNew(i, metadata); err != nil {
			return err
		}
		values.add(metadata)
	}
	return nil
}

var importActions = [...]string{
	importing.ImportAdd: "add", importing.ImportSkip: "skip",
	importing.ImportRefresh: "refresh", importing.ImportUnchanged: "unchanged",
}

var importReasons = [...]string{
	importing.ImportNew:               "new entry",
	importing.ImportIdentical:         "identical to",
	importing.ImportSameBatch:         "identical to an earlier item in this import",
	importing.ImportSameServerInBatch: "new entry; also uses an API Server shown above",
	importing.ImportRequiresRefresh:   "source changed; use --refresh for",
}

func writeCLIImportPreview(u cliUI, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) {
	tr := u.lang.Text
	title := "Import preview"
	if onlyRefreshItems(items) {
		title = "Refresh preview"
		source = importing.ImportSource{}
	}
	u.heading(tr(title))
	u.fields(presentation.Indent, field("Target", tr("Active library")))
	switch source.Kind {
	case importing.LocalFile:
		u.fields(presentation.Indent, field("Local kubeconfig file", source.Locator))
	case importing.LegacyFiles:
		u.note(tr("Legacy ~/.kube/config-* files"), presentation.Plain)
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		u.fields(presentation.Indent, field("SSH host", source.Locator), field("Source path", path))
	}
	writeItem := func(item importing.ImportItem) {
		role := presentation.Plain
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			role = presentation.Focus
		}
		u.result(importActions[item.Action], item.Metadata.Name, role)
		if item.Action == importing.ImportRefresh {
			fields, notes := refreshPreview(u.lang, item)
			u.fields(presentation.Indent, fields...)
			for _, note := range notes {
				u.note(note, presentation.Plain)
			}
			return
		}
		reason := tr(importReasons[item.Reason])
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fields := []detailField{field("Context", item.Context), field("API Server", item.Server), field("Reason", reason)}
		if item.Action == importing.ImportAdd {
			for _, f := range []detailField{field("Group", item.Metadata.Group), field("Tags", strings.Join(item.Metadata.Tags, ", ")),
				field("Description", item.Metadata.Description)} {
				if f.value != "" {
					fields = append(fields, f)
				}
			}
		}
		if len(item.Dependencies) > 0 {
			fields = append(fields, field("Dependencies", u.lang.Dependencies(item.Dependencies)))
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
		var fields []detailField
		if problem.Context != "" {
			fields = append(fields, field("Context", problem.Context))
		}
		fields = append(fields, field("Reason", u.lang.Localize(problem.Err).Error()))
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
		return importing.ImportSource{}, errCancelled
	default:
		return importing.ImportSource{}, errors.New("unknown source")
	}
	ask := a.console.ask
	if kind == importing.LocalFile {
		ask = a.askLocalImportPath
	}
	return readImportSource(kind, a.lang, ask)
}

func readImportSource(kind importing.SourceKind, lang locale.Language, ask func(string) (string, error)) (importing.ImportSource, error) {
	tr := lang.Text
	source := importing.ImportSource{Kind: kind}
	var err error
	switch kind {
	case importing.LocalFile:
		source.Locator, err = ask(tr("Local kubeconfig path (empty to cancel): "))
	case importing.LegacyFiles:
		return source, nil
	case importing.SSHHost:
		source.Locator, err = ask(tr("SSH alias, address or user@host (empty to cancel): "))
	}
	if err != nil {
		return source, err
	}
	if source.Locator == "" {
		return source, errCancelled
	}
	if source.Kind == importing.SSHHost {
		source.Path, err = ask(fmt.Sprintf(tr("Remote kubeconfig path [%s] (/cancel to cancel): "), importing.DefaultRemotePath))
		if source.Path == "/cancel" && err == nil {
			return source, errCancelled
		}
	}
	return source, err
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
	u.fields(presentation.Indent, field("Source", source))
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
			u.fields(presentation.Indent, detailField{"Problem", a.lang.Localize(option.Problem).Error(), presentation.Warning})
		} else {
			u.fields(presentation.Indent, field("API Server", option.Details.Server),
				field("User", option.Details.User), field("Namespace", namespaceLabel(a.lang, option.Details.Namespace, option.Details.NamespaceImplicit)))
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
		return nil, errCancelled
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
