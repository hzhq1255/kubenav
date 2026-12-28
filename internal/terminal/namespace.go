package terminal

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) chooseNamespace(env string) (string, activation.NamespaceTarget, error) {
	if a.fullScreenSelector() {
		name, target, err := selector.ChooseNamespace(nil, a.lang, a.namespaces, env)
		if !errors.Is(err, selector.ErrUnavailable) {
			return name, target, err
		}
	}
	// 重定向了输入但没有提供选择时，不查询集群，也不显示无法操作的菜单。
	if _, err := a.console.In.Peek(1); errors.Is(err, io.EOF) {
		return "", activation.NamespaceTarget{}, errors.New("specify a namespace with 'kubenav ns NAMESPACE' when not in an interactive terminal")
	} else if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	candidates, err := a.namespaces.Candidates(env, interaction.DefaultProbeTimeout)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	current := candidates.Current
	if current == "" {
		current = "default"
	}
	name, err := a.chooseNumberedNamespace(candidates, current)
	return name, candidates.Target, err
}

func (a app) chooseNumberedNamespace(candidates activation.NamespaceCandidates, current string) (string, error) {
	u := view.New(a.console.Out, a.lang)
	role := presentation.Plain
	if !candidates.Online && candidates.Reason != "" {
		role = presentation.Warning
	}
	hint := selector.NamespaceHint(a.lang, candidates)
	if hint != "" {
		u.Note(hint, role)
	}
	names := candidates.Names
	if len(names) == 0 {
		return "", errors.New("No matching namespaces")
	}
	u.Heading(a.lang.Text("Choose a namespace"))
	if slices.Contains(names, current) {
		u.Note(a.lang.Text("* = current namespace"), presentation.Plain)
	}
	for i, name := range names {
		fmt.Fprintf(a.console.Out, "%d. %1s %s\n", i+1, interaction.CurrentMark(name, current), presentation.Display(name))
	}
	answer, err := a.console.Ask(a.lang.Text("Enter a number (q or Enter to cancel): "))
	if err != nil {
		return "", err
	}
	if answer == "" || answer == "q" {
		return "", interaction.ErrCancelled
	}
	number, err := strconv.Atoi(answer)
	if err != nil || number < 1 || number > len(names) {
		return "", errors.New("invalid selection")
	}
	return names[number-1], nil
}
