package terminal

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) sourcePrompt() (importing.ImportSource, error) {
	u := view.New(a.console.Out, a.lang)
	u.Heading(a.lang.Text("Import source"))
	for i, label := range []string{"Local kubeconfig file", "Legacy ~/.kube/config-* files", "SSH host"} {
		fmt.Fprintf(u.Out, "  %d. %s\n", i+1, a.lang.Text(label))
	}
	answer, err := a.console.Ask(a.lang.Text("Enter a number (q or Enter to cancel): "))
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
	ask := a.console.Ask
	if kind == importing.LocalFile {
		ask = func(prompt string) (string, error) { return a.console.AskLocalImportPath(a.stdin, a.terminal, prompt) }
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
	u := view.New(a.console.Out, a.lang)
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
	answer, err := a.console.Ask(fmt.Sprintf(a.lang.Text("Contexts (comma-separated numbers, all, q; default %s): "), defaultChoice))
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
