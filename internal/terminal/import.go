package terminal

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/spf13/cobra"
)

type names []string

func (n *names) String() string { return strings.Join(*n, ", ") }
func (n *names) Set(value string) error {
	*n = append(*n, value)
	return nil
}

type importRequest struct {
	source      importconfig.ImportSource
	metadata    catalog.Metadata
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
				request.source.Kind = importconfig.LegacyFiles
			case *host != "":
				request.source.Kind, request.source.Locator = importconfig.SSHHost, *host
			case len(args) > 0 && args[0] != "":
				request.source.Kind, request.source.Locator = importconfig.LocalFile, args[0]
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
	tr := a.lang.text
	u := newCLIUI(a.console.out, a.lang)
	if !request.noEdit {
		if err := editImport(plan, existing, a.form); err != nil {
			return err
		}
	}
	items := plan.Items()
	writeCLIImportPreview(u, request.source, items, problems)
	if !plan.HasChanges() {
		if len(problems) > 0 {
			return errors.New("no valid changes to import")
		}
		u.note(tr("No changes to write."), uiPlain)
		return nil
	}
	if err := a.console.confirm(tr("Write the previewed changes?")); err != nil {
		return err
	}
	count, err := plan.Commit()
	if err == nil {
		if skipped := len(items) + len(problems) - count; skipped > 0 {
			u.note(fmt.Sprintf(tr("Saved %d entries; %d not written (see preview)."), count, skipped), uiWarning)
		} else {
			u.note(strings.TrimSuffix(fmt.Sprintf(tr("Saved %d entries.\n"), count), "\n"), uiSuccess)
		}
	}
	return err
}

type importSelection struct {
	names  []string
	all    bool
	choose func(string, []importconfig.SourceContext) ([]string, error)
}

type importSourceLister interface {
	ImportSources(importconfig.ImportSource) ([]importconfig.Source, error)
}

func collectImport(ctx context.Context, importer importSourceLister, input importconfig.ImportSource, metadata catalog.Metadata, selection importSelection) (importconfig.ImportDraft, []importconfig.ImportProblem, error) {
	draft := importconfig.NewImportDraft()
	sources, err := importer.ImportSources(input)
	if err != nil {
		return draft, nil, err
	}
	var problems []importconfig.ImportProblem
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
			problems = append(problems, importconfig.ImportProblem{Source: source.Label(), Err: err})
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

func (selection importSelection) add(ctx context.Context, draft importconfig.ImportDraft, opened importconfig.OpenSource, label string, metadata catalog.Metadata) (problems []importconfig.ImportProblem, err error) {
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

func editImport(plan importconfig.ImportPlan, existing []catalog.Metadata, edit func(string, *catalog.Metadata, suggestions) error) error {
	var values suggestions
	for _, metadata := range existing {
		values.add(metadata)
	}
	for i, item := range plan.Items() {
		if item.Action != catalog.ImportAdd {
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
	catalog.ImportAdd: "add", catalog.ImportSkip: "skip",
	catalog.ImportRefresh: "refresh", catalog.ImportUnchanged: "unchanged",
}

var importReasons = [...]string{
	catalog.ImportNew:               "new entry",
	catalog.ImportIdentical:         "identical to",
	catalog.ImportSameBatch:         "identical to an earlier item in this import",
	catalog.ImportSameServerInBatch: "new entry; also uses an API Server shown above",
	catalog.ImportKeepMetadata:      "keep ID and management info:",
	catalog.ImportRequiresRefresh:   "source changed; use --refresh for",
}

func writeCLIImportPreview(u cliUI, source importconfig.ImportSource, items []importconfig.ImportItem, problems []importconfig.ImportProblem) {
	tr := u.lang.text
	u.heading(tr("Import preview"))
	u.fields(uiIndent, field("Target", tr("Active library")))
	switch source.Kind {
	case importconfig.LocalFile:
		u.fields(uiIndent, field("Local kubeconfig file", source.Locator))
	case importconfig.LegacyFiles:
		u.note(tr("Legacy ~/.kube/config-* files"), uiPlain)
	case importconfig.SSHHost:
		path := source.Path
		if path == "" {
			path = importconfig.DefaultRemotePath
		}
		u.fields(uiIndent, field("SSH host", source.Locator), field("Source path", path))
	}
	writeItem := func(item importconfig.ImportItem) {
		role := uiPlain
		if item.Action == catalog.ImportAdd || item.Action == catalog.ImportRefresh {
			role = uiFocus
		}
		u.result(importActions[item.Action], item.Metadata.Name, role)
		reason := tr(importReasons[item.Reason])
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fields := []detailField{field("Context", item.Context), field("API Server", item.Server), field("Reason", reason)}
		if item.Action == catalog.ImportAdd {
			for _, f := range []detailField{field("Group", item.Metadata.Group), field("Tags", strings.Join(item.Metadata.Tags, ", ")),
				field("Description", item.Metadata.Description)} {
				if f.value != "" {
					fields = append(fields, f)
				}
			}
		}
		if len(item.Dependencies) > 0 {
			fields = append(fields, field("Dependencies", u.lang.dependencies(item.Dependencies)))
		}
		u.fields(uiIndent, fields...)
		if item.Action == catalog.ImportAdd && item.ExistingServer {
			u.note(tr("API Server also used by an existing entry"), uiWarning)
		}
		if item.Action == catalog.ImportRefresh {
			u.note(tr("Refreshing clears the previous probe result."), uiPlain)
		}
	}
	fmt.Fprintln(u.out)
	for _, item := range items {
		writeItem(item)
	}
	for _, problem := range problems {
		u.result("Invalid", problem.Source, uiWarning)
		var fields []detailField
		if problem.Context != "" {
			fields = append(fields, field("Context", problem.Context))
		}
		fields = append(fields, field("Reason", u.lang.localize(problem.Err).Error()))
		u.fields(uiIndent, fields...)
	}
}

// 原 TUI 预览由后续阶段迁移；它仍直接拿到用例的预览数据。
func writeImportPreview(out io.Writer, lang language, items []importconfig.ImportItem, problems []importconfig.ImportProblem) {
	tr := lang.text
	fmt.Fprintln(out, "\n"+tr("Import preview"))
	for _, problem := range problems {
		label := problem.Source
		if problem.Context != "" {
			label += " [" + problem.Context + "]"
		}
		fmt.Fprintln(out, tr("invalid:"), display(label+": "+lang.localize(problem.Err).Error()))
	}
	for _, item := range items {
		reason := tr(importReasons[item.Reason])
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fmt.Fprintf(out, "%s: %s [%s] | %s | %s", tr(importActions[item.Action]),
			display(item.Metadata.Name), display(item.Context), display(item.Server), reason)
		if item.Action == catalog.ImportAdd && item.ExistingServer {
			fmt.Fprint(out, " | "+tr("API Server also used by an existing entry"))
		}
		if len(item.Dependencies) > 0 {
			fmt.Fprintf(out, tr(" | dependencies: %s"), lang.dependencies(item.Dependencies))
		}
		fmt.Fprintln(out)
	}
}

func (a app) sourcePrompt() (importconfig.ImportSource, error) {
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.text("Import source"))
	for i, label := range []string{"Local kubeconfig file", "Legacy ~/.kube/config-* files", "SSH host"} {
		fmt.Fprintf(u.out, "  %d. %s\n", i+1, a.lang.text(label))
	}
	answer, err := a.console.ask(a.lang.text("Enter a number (q or Enter to cancel): "))
	if err != nil {
		return importconfig.ImportSource{}, err
	}
	var kind importconfig.SourceKind
	switch answer {
	case "1", "local":
		kind = importconfig.LocalFile
	case "2", "legacy":
		kind = importconfig.LegacyFiles
	case "3", "ssh":
		kind = importconfig.SSHHost
	case "", "q":
		return importconfig.ImportSource{}, errCancelled
	default:
		return importconfig.ImportSource{}, errors.New("unknown source")
	}
	return readImportSource(kind, a.lang, a.console.ask)
}

func readImportSource(kind importconfig.SourceKind, lang language, ask func(string) (string, error)) (importconfig.ImportSource, error) {
	tr := lang.text
	source := importconfig.ImportSource{Kind: kind}
	var err error
	switch kind {
	case importconfig.LocalFile:
		source.Locator, err = ask(tr("Local kubeconfig path (empty to cancel): "))
	case importconfig.LegacyFiles:
		return source, nil
	case importconfig.SSHHost:
		source.Locator, err = ask(tr("SSH alias, address or user@host (empty to cancel): "))
	}
	if err != nil {
		return source, err
	}
	if source.Locator == "" {
		return source, errCancelled
	}
	if source.Kind == importconfig.SSHHost {
		source.Path, err = ask(fmt.Sprintf(tr("Remote kubeconfig path [%s] (/cancel to cancel): "), importconfig.DefaultRemotePath))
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

func importContextOptions(lang language, contexts []importconfig.SourceContext) []contextOption {
	options := make([]contextOption, 0, len(contexts))
	for _, context := range contexts {
		details := context.Details
		label := strings.Join([]string{details.User, details.Server, details.Namespace}, " | ")
		if context.Problem != nil {
			label = lang.text("invalid:") + " " + lang.localize(context.Problem).Error()
		}
		options = append(options, contextOption{context.Name, label, context.Current})
	}
	return options
}

func (a app) chooseContexts(source string, contexts []importconfig.SourceContext) ([]string, error) {
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.text("Select contexts"))
	u.fields(uiIndent, field("Source", source))
	defaultChoice := ""
	var names []string
	for i, option := range contexts {
		mark := ""
		if option.Current {
			mark = " *"
			defaultChoice = strconv.Itoa(i + 1)
		}
		u.heading(fmt.Sprintf("%d. %s%s", i+1, display(option.Name), mark))
		if option.Problem != nil {
			u.fields(uiIndent, detailField{"Problem", a.lang.localize(option.Problem).Error(), uiWarning})
		} else {
			u.fields(uiIndent, field("API Server", option.Details.Server),
				field("User", option.Details.User), field("Namespace", namespaceLabel(a.lang, option.Details.Namespace, option.Details.NamespaceImplicit)))
		}
		names = append(names, option.Name)
	}
	if defaultChoice != "" {
		u.note(a.lang.text("* = source current context"), uiPlain)
	}
	answer, err := a.console.ask(fmt.Sprintf(a.lang.text("Contexts (comma-separated numbers, all, q; default %s): "), defaultChoice))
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
