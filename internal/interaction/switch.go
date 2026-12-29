package interaction

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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

func SwitchNotice(lang locale.Language, local bool, directory switchDirectory, checker defaultOverrideChecker, id string, relative kube.RelativeReferences) string {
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

func CurrentDetailFields(lang locale.Language, active activation.Current, defaultID string, fromEnv bool) (string, [][]DetailField) {
	d := active.Details
	scope := []DetailField{Field("Scope", lang.Text("Outside the library"))}
	if active.Managed != nil {
		scope = []DetailField{Field("Managed entry", active.Managed.Name), Field("ID", active.Managed.ID)}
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
	scope = append(scope, Field("Activation", origin))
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
