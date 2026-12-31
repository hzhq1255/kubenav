package interaction

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type switchDirectory interface {
	Entries() ([]model.Entry, error)
	ConfigPath(string) string
}

type defaultOverrideChecker interface {
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
}

func SwitchNotice(lang i18n.Language, local bool, directory switchDirectory, checker defaultOverrideChecker, id string, relative kube.RelativeReferences) string {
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

func activationLabel(lang i18n.Language, active activation.Current, fromEnv bool) string {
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
	return origin
}

// CurrentHeading 仅用于交互终端。会话与默认即使源自同一条目，也分别标明作用域。
func CurrentHeading(lang i18n.Language, active activation.Current, fromEnv bool) string {
	name := active.Details.Context
	if active.Managed != nil {
		name = active.Managed.Name
	}
	origin := activationLabel(lang, active, fromEnv)
	title := lang.Format("Current: %s · %s", name, origin)
	if active.Global != nil && (active.Managed == nil || active.Managed.ID != active.Global.ID || fromEnv || active.Scope == "session" || active.Scope == "run") {
		title += lang.Format(" · Global default: %s", active.Global.Name)
	}
	return title
}

func CurrentDetailFields(lang i18n.Language, active activation.Current, defaultID string, fromEnv bool) (string, [][]DetailField) {
	d := active.Details
	scope := []DetailField{Field("Scope", lang.Text("Outside the library"))}
	if active.Managed != nil {
		scope = []DetailField{Field("Managed entry", active.Managed.Name), Field("ID", active.Managed.ID)}
	}
	scope = append(scope, Field("Activation", activationLabel(lang, active, fromEnv)))
	defaultValue := defaultID
	switch {
	case defaultID == "":
		defaultValue = lang.Text("Outside the library or unset")
	case active.Managed != nil && active.Managed.ID == defaultID:
		defaultValue = lang.Text("Matches the effective entry")
	}
	scope = append(scope, Field("Global default", defaultValue))
	if active.Managed != nil {
		scope = append(scope, probeHistoryFields(lang, active.Managed.Probe)...)
	}
	refs := []DetailField{Field("Context", d.Context), Field("User", d.User), Field("Cluster", d.Cluster),
		Field("Namespace", NamespaceLabel(lang, d.Namespace, d.NamespaceImplicit)), Field("API Server", d.Server)}
	var sources []DetailField
	if len(active.Sources) > 0 {
		for i, source := range active.Sources {
			sources = append(sources, Field(fmt.Sprintf(lang.Text("Config source %d"), i+1), source))
		}
	}
	sources = append(sources, Field("Effective context from", active.ContextSource), Field("Cluster from", active.ClusterSource))
	if d.User != "" {
		sources = append(sources, Field("User from", active.UserSource))
	}
	return d.Context, [][]DetailField{scope, refs, sources}
}
