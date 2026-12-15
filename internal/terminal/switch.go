package terminal

import (
	"fmt"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/spf13/cobra"
)

func (a app) use(query string, local bool) error {
	title := "Global default · Choose a context"
	if local {
		title = "Current session · Choose a context"
	}
	item, err := a.chooseWithTitle(query, title)
	if err != nil {
		return err
	}
	if !local {
		return a.switchDefault(item.ID)
	}
	adopted, err := a.environment.PrepareSwitch(item.ID)
	if err != nil {
		return err
	}
	if adopted {
		fmt.Fprintln(a.console.out, a.lang.text("Config changed; switching will use the current file."))
	}
	target, err := a.environment.ShellPath(item.ID)
	if err != nil {
		return err
	}
	// 原始路径与给 zsh 包装函数的本地化提示分开输出。
	if a.shellWrapper {
		message := fmt.Sprintf(a.lang.text("Switched (env): %s"), display(target))
		if _, err := fmt.Fprintln(a.out, "KSWITCH-ENV "+message); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(a.out, target)
	return err
}

func (a app) switchDefault(id string) error {
	adopted, err := a.environment.PrepareSwitch(id)
	if err != nil {
		return err
	}
	if adopted {
		newCLIUI(a.console.out, a.lang).note(a.lang.text("Config changed; switching will use the current file."), uiWarning)
	}
	entry, err := a.environment.SwitchDefault(id)
	if err == nil {
		if a.tuiAdapter() {
			fmt.Fprintf(a.out, a.lang.text("Global default: %s (%s)\n"), display(entry.Name), entry.ID)
		} else {
			newCLIUI(a.out, a.lang).result("Switched global default", entry.Name+" ("+entry.ID+")", uiSuccess)
		}
	}
	return err
}

type currentOutput string

const (
	currentDetails    currentOutput = ""
	currentPrompt     currentOutput = "prompt"
	currentConfigName currentOutput = "get-config-name"
	currentContext    currentOutput = "get-context"
	currentUser       currentOutput = "get-user"
	currentCluster    currentOutput = "get-cluster"
	currentNamespace  currentOutput = "get-namespace"
)

var currentFields = [...]struct {
	mode currentOutput
	help string
}{
	{currentConfigName, "Print only the effective config name"},
	{currentContext, "Print only the effective context name"},
	{currentUser, "Print only the kubeconfig user name"},
	{currentCluster, "Print only the kubeconfig cluster name"},
	{currentNamespace, "Print only the effective namespace"},
}

func currentMode(args []string) (currentOutput, bool) {
	if len(args) == 0 {
		return currentDetails, true
	}
	if len(args) == 1 {
		if args[0] == "--prompt" {
			return currentPrompt, true
		}
		for _, field := range currentFields {
			if args[0] == "--"+string(field.mode) {
				return field.mode, true
			}
		}
	}
	return currentDetails, false
}

func (a app) newCurrentCommand() *cobra.Command {
	cmd := exactCommand(currentCommandName, "Show the effective kubeconfig", func(args []string) error {
		mode, ok := currentMode(args)
		if !ok {
			return flagSyntax
		}
		return a.current(mode)
	})
	for _, field := range currentFields {
		cmd.Flags().Bool(string(field.mode), false, field.help)
	}
	return cmd
}

func (a app) current(mode currentOutput) error {
	active, err := a.environment.Current(os.Getenv("KUBECONFIG"))
	if err != nil {
		return err
	}
	details := active.Details
	name := details.Context
	if active.Managed != nil {
		name = active.Managed.Name
	}
	if mode == currentPrompt {
		fmt.Fprintf(a.out, "%s\n%s\n%s\n", display(name), display(details.Context), display(details.Namespace))
		return nil
	}
	if mode != currentDetails {
		var value string
		switch mode {
		case currentConfigName:
			value = name
		case currentContext:
			value = details.Context
		case currentUser:
			value = details.User
		case currentCluster:
			value = details.Cluster
		case currentNamespace:
			value = details.Namespace
			if value == "" {
				value = "default"
			}
		}
		_, err := fmt.Fprintln(a.out, display(value))
		return err
	}
	if !a.tuiAdapter() {
		title, groups := currentDetailFields(a.lang, active, a.environment.DefaultID(), os.Getenv("KUBECONFIG") != "")
		newCLIUI(a.out, a.lang).detail(title, groups...)
		return nil
	}
	tr := a.lang.text
	fmt.Fprintf(a.out, tr("Context: %s\nAPI Server: %s\nUser: %s\nNamespace: %s\n"),
		display(details.Context), display(details.Server), display(details.User), display(details.Namespace))
	var sources []string
	for _, source := range active.Sources {
		if source != "" {
			sources = append(sources, display(source))
		}
	}
	fmt.Fprintf(a.out, tr("Config sources (precedence order): %s\nEffective context from: %s\nCluster from: %s\n"),
		strings.Join(sources, " : "), display(active.ContextSource), display(active.ClusterSource))
	if details.User != "" {
		fmt.Fprintf(a.out, tr("User from: %s\n"), display(active.UserSource))
	}
	if active.Managed != nil {
		fmt.Fprintf(a.out, tr("Managed: %s (%s)\n"), display(name), active.Managed.ID)
	}
	return nil
}

func currentDetailFields(lang language, active activation.Current, defaultID string, fromEnv bool) (string, [][]detailField) {
	d := active.Details
	scope := []detailField{field("Scope", lang.text("Outside the library"))}
	if active.Managed != nil {
		scope = []detailField{field("Managed entry", active.Managed.Name), field("ID", active.Managed.ID)}
	}
	origin := lang.text("Global default")
	if fromEnv {
		origin = "KUBECONFIG"
	}
	scope = append(scope, field("Activation", origin))
	defaultValue := defaultID
	switch {
	case defaultID == "":
		defaultValue = lang.text("Outside the library or unset")
	case active.Managed != nil && active.Managed.ID == defaultID:
		defaultValue = lang.text("Matches the effective entry")
	}
	scope = append(scope, field("Global default", defaultValue))
	refs := []detailField{field("Context", d.Context), field("User", d.User), field("Cluster", d.Cluster),
		field("Namespace", namespaceLabel(lang, d.Namespace, d.NamespaceImplicit)), field("API Server", d.Server)}
	var sources []detailField
	if len(active.Sources) > 0 {
		for i, source := range active.Sources {
			sources = append(sources, field(fmt.Sprintf(lang.text("Config source %d"), i+1), source))
		}
	}
	sources = append(sources, field("Effective context from", active.ContextSource), field("Cluster from", active.ClusterSource))
	if d.User != "" {
		sources = append(sources, field("User from", active.UserSource))
	}
	return d.Context, [][]detailField{scope, refs, sources}
}
