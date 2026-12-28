package terminal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

// shortcutEnv 只为 zsh 快捷入口解析环境操作。选择结果走 stdout，菜单和诊断走 stderr。
func (a app) shortcutEnv(args []string) error {
	if len(args) == 0 {
		return flagSyntax
	}
	op, args := args[0], args[1:]
	switch op {
	case "help":
		if len(args) != 0 {
			return flagSyntax
		}
		u := newCLIUI(a.out, a.lang)
		u.heading(a.lang.Text("Zsh shortcut only"))
		writeHelpLine(u, presentation.Indent, "-e, --env [NAME|ID]", a.lang.Text("Set KUBECONFIG in this shell (shared file)"))
		writeHelpLine(u, presentation.Indent, "--unset", a.lang.Text("Clear KUBECONFIG in this shell"))
		return nil
	case "unset":
		if len(args) != 0 {
			return flagSyntax
		}
	case "select":
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
			return flagSyntax
		}
		if len(args) > 1 {
			return flagSyntax
		}
	default:
		return flagSyntax
	}
	scope, err := a.runtime.Scope()
	if err != nil {
		return err
	}
	if scope != "global" {
		return errors.New("exit shell or run before changing KUBECONFIG")
	}
	if op == "unset" {
		return nil
	}
	target, err := a.chooseTarget(strings.Join(args, ""), "Current terminal · Choose a context")
	if err != nil {
		return err
	}
	path := a.directory.ConfigPath(target.ID)
	if strings.ContainsAny(path, ":\r\n") {
		return errors.New("managed path cannot be represented as one KUBECONFIG entry")
	}
	if _, err := a.environment.PrepareSwitch(target); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, path)
	return err
}

func (a app) use(query string) error {
	title := "Global default · Choose a context"
	scope, err := a.runtime.Scope()
	if err != nil {
		return err
	}
	if scope != "global" {
		title = "Current session · Choose a context"
	}
	target, err := a.chooseTarget(query, title)
	if err != nil {
		return err
	}
	return a.switchDefault(target)
}

func (a app) switchDefault(target activation.SwitchTarget) error {
	adopted, err := a.environment.PrepareSwitch(target)
	if err != nil {
		return err
	}
	if adopted {
		newCLIUI(a.console.out, a.lang).note(a.lang.Text("Config changed; switching will use the current file."), presentation.Warning)
	}
	entry, err := a.environment.SwitchDefault(target)
	if err == nil {
		label := "Switched global default"
		if a.local {
			label = "Switched session"
		}
		newCLIUI(a.out, a.lang).result(label, entry.Name+" ("+entry.ID+")", presentation.Success)
		if notice := a.switchNotice(entry.ID, entry.RelativeReferences); notice != "" {
			newCLIUI(a.console.out, a.lang).note(notice, presentation.Warning)
		}
	}
	return err
}

func (a app) switchNotice(id string, relative kube.RelativeReferences) string {
	return switchNotice(a.lang, a.local, a.directory, a.environment, id, relative)
}

type defaultOverrideChecker interface {
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
}

func switchNotice(lang locale.Language, local bool, directory environment.Directory, checker defaultOverrideChecker, id string, relative kube.RelativeReferences) string {
	env := os.Getenv("KUBECONFIG")
	if local || env == "" {
		return ""
	}
	target := directory.ConfigPath(id)
	if !checker.OverridesDefault(env, target, relative) {
		return ""
	}
	if strings.ContainsRune(env, os.PathListSeparator) {
		return lang.Text("This shell still uses the KUBECONFIG list. Check kubenav current.")
	}
	notice := lang.Text("KUBECONFIG still overrides the global default in this shell.")
	// 插件只导出受管路径，没有来源标记。即使完全匹配，也只能给条件式建议。
	if filepath.Dir(env) != filepath.Dir(target) {
		return notice
	}
	entries, err := directory.Entries()
	if err != nil {
		return notice
	}
	for _, entry := range entries {
		if env == directory.ConfigPath(entry.ID) {
			return notice + " " + lang.Text("If you used your zsh shortcut with -e, use the same shortcut with --unset.")
		}
	}
	return notice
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
	cmd := &cobra.Command{Use: currentCommandName, Short: "Show the effective kubeconfig"}
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	prompt := cmd.Flags().Bool("prompt", false, "")
	_ = cmd.Flags().MarkHidden("prompt")
	for _, field := range currentFields {
		cmd.Flags().Bool(string(field.mode), false, field.help)
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 || cmd.Flags().NFlag() > 1 {
			return flagSyntax
		}
		if cmd.Flags().Changed("output") {
			format, err := parseCatalogOutput(*output)
			if err != nil || format == catalogOutputTable {
				return flagSyntax
			}
			return a.currentMachine(format)
		}
		if *prompt {
			return a.current(currentPrompt)
		}
		for _, field := range currentFields {
			if selected, _ := cmd.Flags().GetBool(string(field.mode)); selected {
				return a.current(field.mode)
			}
		}
		if cmd.Flags().NFlag() != 0 {
			return flagSyntax
		}
		return a.current(currentDetails)
	}
	return cmd
}

func (a app) currentMachine(format catalogOutputFormat) error {
	env := os.Getenv("KUBECONFIG")
	cur, err := a.environment.Current(env)
	if err != nil {
		return err
	}
	return writeMachine(a.out, currentObject(cur), format)
}

func (a app) current(mode currentOutput) error {
	read := a.environment.Effective
	if mode == currentDetails {
		read = a.environment.Current
	}
	active, err := read(os.Getenv("KUBECONFIG"))
	if err != nil {
		return err
	}
	details := active.Details
	name := details.Context
	if active.Managed != nil {
		name = active.Managed.Name
	}
	if mode == currentPrompt {
		fmt.Fprintf(a.out, "%s\n%s\n%s\n", presentation.Display(name), presentation.Display(details.Context), presentation.Display(details.Namespace))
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
		_, err := fmt.Fprintln(a.out, presentation.Display(value))
		return err
	}
	title, groups := currentDetailFields(a.lang, active, active.GlobalID(), os.Getenv("KUBECONFIG") != "")
	ui := newCLIUI(a.out, a.lang)
	if ui.sized && ui.width < presentation.Narrow {
		scope, refs, sources := groups[0], groups[1], groups[2]
		// 按加载优先级完整列出路径，实际各引用仍标明它来自哪一项。
		paths, origins := sources[:len(active.Sources)], sources[len(active.Sources):]
		for i, origin := range origins {
			for _, path := range paths {
				if path.value != "" && origin.value == path.value {
					origins[i].value = path.label
					break
				}
			}
		}
		// 标题仍显示实际 context；长路径之后保留当前条目、作用域和命名空间。
		ui.detailWithLeadingVerbatimValues(title, len(paths), sources, scope, refs)
		return nil
	}
	ui.detail(title, groups...)
	return nil
}

func currentDetailFields(lang locale.Language, active activation.Current, defaultID string, fromEnv bool) (string, [][]detailField) {
	d := active.Details
	scope := []detailField{field("Scope", lang.Text("Outside the library"))}
	if active.Managed != nil {
		scope = []detailField{field("Managed entry", active.Managed.Name), field("ID", active.Managed.ID)}
	}
	origin := lang.Text("Global default")
	if fromEnv {
		origin = "KUBECONFIG"
	}
	if active.Scope == "session" {
		origin = lang.Text("Isolated shell")
	}
	if active.Scope == "run" {
		origin = lang.Text("Isolated command")
	}
	scope = append(scope, field("Activation", origin))
	defaultValue := defaultID
	switch {
	case defaultID == "":
		defaultValue = lang.Text("Outside the library or unset")
	case active.Managed != nil && active.Managed.ID == defaultID:
		defaultValue = lang.Text("Matches the effective entry")
	}
	scope = append(scope, field("Global default", defaultValue))
	if active.Managed != nil {
		scope = append(scope, probeHistoryFields(lang, active.Managed.Probe)...)
	}
	refs := []detailField{field("Context", d.Context), field("User", d.User), field("Cluster", d.Cluster),
		field("Namespace", namespaceLabel(lang, d.Namespace, d.NamespaceImplicit)), field("API Server", d.Server)}
	var sources []detailField
	if len(active.Sources) > 0 {
		for i, source := range active.Sources {
			sources = append(sources, field(fmt.Sprintf(lang.Text("Config source %d"), i+1), source))
		}
	}
	sources = append(sources, field("Effective context from", active.ContextSource), field("Cluster from", active.ClusterSource))
	if d.User != "" {
		sources = append(sources, field("User from", active.UserSource))
	}
	return d.Context, [][]detailField{scope, refs, sources}
}
