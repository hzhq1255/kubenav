package interaction

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func CurrentMark(id, defaultID string) string {
	if id != "" && id == defaultID {
		return "*"
	}
	return ""
}

func SelectorNamespace(item environment.Item, lang locale.Language) string {
	return NamespaceLabel(lang, item.Namespace, item.NamespaceImplicit)
}

func EntryDetails(lang locale.Language, item environment.Item, defaultID, path string) [][]DetailField {
	defaultState := "no"
	if CurrentMark(item.ID, defaultID) != "" {
		defaultState = "yes"
	}
	source := item.Source.Locator
	if item.Source.Path != "" {
		source += ":" + item.Source.Path
	}
	config := []DetailField{Field("Source type", lang.Text(item.Source.Kind)), Field("Source", source), Field("Config file", path)}
	if item.ConfigProblem != nil {
		config = append(config, DetailField{"Config problem", ErrorText(lang, item.ConfigProblem, "invalid managed kubeconfig"), presentation.Failure})
	}
	if len(item.Dependencies) > 0 {
		config = append(config, Field("Dependencies", lang.Dependencies(item.Dependencies)))
	}
	return [][]DetailField{
		{Field("ID", item.ID), Field("Global default", lang.Text(defaultState)), Field("Group", item.Group),
			Field("Tags", strings.Join(item.Tags, ", ")), Field("Description", item.Description)},
		{Field("Context", item.Context), Field("User", item.User), Field("Cluster", item.Cluster),
			Field("Namespace", SelectorNamespace(item, lang)), Field("API Server", item.Server)},
		config, probeHistoryFields(lang, item.Probe),
	}
}

func probeHistoryFields(lang locale.Language, probe model.Probe) []DetailField {
	status := probe.Status
	if status == "" {
		status = "not probed"
	}
	history := []DetailField{{"Last probe", lang.Text(status), ServiceRole(status)}}
	if probe.Version != "" {
		history = append(history, Field("Kubernetes version (last)", probe.Version))
	}
	if !probe.Time.IsZero() {
		history = append(history, Field("Last probed", probe.Time.Format("2006-01-02 15:04:05 MST")))
	}
	return history
}
