package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) newNamespaceCommand() *cobra.Command {
	return cli.ExactCommand("ns [NAMESPACE]", "Switch the effective namespace", func(args []string) error {
		env := os.Getenv("KUBECONFIG")
		if _, err := a.runtime.Scope(); err != nil {
			return err
		}
		switch len(args) {
		case 0:
			namespace, target, err := a.chooseNamespace(env)
			if err != nil {
				return err
			}
			return a.namespaceResult(a.namespaces.SwitchSelected(env, namespace, target))
		case 1:
			return a.namespaceResult(a.namespaces.Switch(env, args[0]))
		default:
			return cli.ErrSyntax
		}
	})
}

func (a app) namespaceResult(change activation.NamespaceChange, err error) error {
	if err != nil {
		return err
	}
	u := newCLIUI(a.out, a.lang)
	if err := u.result("Updated namespace", fmt.Sprintf(a.lang.Text("%s (%s)"), change.Namespace, change.Name), presentation.Success); err != nil {
		return err
	}
	if a.local {
		return u.note(a.lang.Text("Only this session was updated."), presentation.Plain)
	}
	return u.note(a.lang.Text("This updates the shared managed entry for all terminals that use it."), presentation.Plain)
}

func (a app) chooseNamespace(env string) (string, activation.NamespaceTarget, error) {
	if a.fullScreenSelector() {
		name, target, err := a.chooseInteractiveNamespace(nil, env)
		if !errors.Is(err, errSelectorUnavailable) {
			return name, target, err
		}
	}
	// 重定向了输入但没有提供选择时，不查询集群，也不显示无法操作的菜单。
	if _, err := a.console.in.Peek(1); errors.Is(err, io.EOF) {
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

func (a app) chooseInteractiveNamespace(screen tcell.Screen, env string) (string, activation.NamespaceTarget, error) {
	local, err := a.namespaces.LocalCandidates(env)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	current := local.Current
	if current == "" {
		current = "default"
	}
	name, err := a.chooseNamespaceOnScreen(screen, local.Names, current, func(ctx context.Context) (activation.NamespaceCandidates, error) {
		return a.namespaces.CandidatesContext(ctx, env, interaction.DefaultProbeTimeout, &local.Target)
	})
	return name, local.Target, err
}

func (a app) namespaceHint(candidates activation.NamespaceCandidates) string {
	if !candidates.Online && candidates.Reason != "" {
		return fmt.Sprintf(a.lang.Text("Server namespaces unavailable (%s); showing local candidates."), a.lang.Text(candidates.Reason))
	}
	if candidates.Online {
		return a.lang.Text("Candidates from the API Server.")
	}
	return a.lang.Text("Local candidates.")
}

func (a app) chooseNumberedNamespace(candidates activation.NamespaceCandidates, current string) (string, error) {
	u := newCLIUI(a.console.out, a.lang)
	role := presentation.Plain
	if !candidates.Online && candidates.Reason != "" {
		role = presentation.Warning
	}
	hint := a.namespaceHint(candidates)
	if hint != "" {
		u.note(hint, role)
	}
	names := candidates.Names
	if len(names) == 0 {
		return "", errors.New("No matching namespaces")
	}
	u.heading(a.lang.Text("Choose a namespace"))
	if slices.Contains(names, current) {
		u.note(a.lang.Text("* = current namespace"), presentation.Plain)
	}
	for i, name := range names {
		fmt.Fprintf(a.console.out, "%d. %1s %s\n", i+1, interaction.CurrentMark(name, current), presentation.Display(name))
	}
	answer, err := a.console.ask(a.lang.Text("Enter a number (q or Enter to cancel): "))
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
