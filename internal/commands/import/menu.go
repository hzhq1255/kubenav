package importcmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

type Menu struct {
	console.Console
	AskLocalPath func(string) (string, error)
}

func (m Menu) Source() (importing.ImportSource, error) {
	u := m.Message()
	u.ReportHeading(m.Lang.Text("Import source"))
	for i, label := range []string{"Local kubeconfig file", "Legacy ~/.kube/config-* files", "SSH host"} {
		u.Line(fmt.Sprintf("  %d. %s", i+1, m.Lang.Text(label)))
	}
	if err := u.Err(); err != nil {
		return importing.ImportSource{}, err
	}
	answer, err := m.Ask(m.Lang.Text("Enter a number (q or Enter to cancel): "))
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
		return importing.ImportSource{}, errs.New("unknown source")
	}
	ask := m.Ask
	if kind == importing.LocalFile {
		ask = m.AskLocalPath
	}
	return interaction.ReadImportSource(kind, m.Lang, ask)
}

func (m Menu) ChooseContexts(source string, contexts []importing.SourceContext) ([]string, error) {
	u := m.Message()
	u.ReportHeading(m.Lang.Text("Select contexts"))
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
			u.Fields(presentation.Indent, interaction.DetailField{Label: "Problem", Value: interaction.ErrorText(m.Lang, option.Problem, "cannot read this source"), Role: presentation.Warning})
		} else {
			u.Fields(presentation.Indent, interaction.Field("API Server", option.Details.Server),
				interaction.Field("User", option.Details.User), interaction.Field("Namespace", interaction.NamespaceLabel(m.Lang, option.Details.Namespace, option.Details.NamespaceImplicit)))
		}
		names = append(names, option.Name)
	}
	if defaultChoice != "" {
		u.Note(m.Lang.Text("* = source current context"), presentation.Plain)
	}
	if err := u.Err(); err != nil {
		return nil, err
	}
	answer, err := m.Ask(fmt.Sprintf(m.Lang.Text("Contexts (comma-separated numbers, all, q; default %s): "), defaultChoice))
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
			return nil, errs.New("invalid context selection")
		}
		if !slices.Contains(chosen, names[number-1]) {
			chosen = append(chosen, names[number-1])
		}
	}
	return chosen, nil
}
