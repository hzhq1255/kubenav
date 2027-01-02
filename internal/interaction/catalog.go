package interaction

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func CurrentMark(id, defaultID string) string {
	if id != "" && id == defaultID {
		return "*"
	}
	return ""
}

func SelectorNamespace(item environment.Item, lang i18n.Language) string {
	return NamespaceLabel(lang, item.Namespace, item.NamespaceImplicit)
}

// ConnectionFields 让摘要按字段取值，不依赖完整详情的分组和下标。
type ConnectionFields struct {
	Context, User, Cluster, Namespace, Server DetailField
}

func connectionFields(context, user, cluster, namespace, server string) ConnectionFields {
	return ConnectionFields{
		Context: Field("Context", context), User: Field("User", user), Cluster: Field("Cluster", cluster),
		Namespace: Field("Namespace", namespace), Server: Field("API Server", server),
	}
}

func (f ConnectionFields) details() []DetailField {
	return []DetailField{f.Context, f.User, f.Cluster, f.Namespace, f.Server}
}

// TargetSummary 只展示 API 来源，不能把完整路径带到选择器或目录。
func TargetSummary(item environment.Item, lang i18n.Language) ConnectionFields {
	return connectionFields(item.Context, item.User, item.Cluster, SelectorNamespace(item, lang), kube.ServerOrigin(item.Server))
}

func EntryDetails(lang i18n.Language, item environment.Item, defaultID, path string) [][]DetailField {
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
		connectionFields(item.Context, item.User, item.Cluster, SelectorNamespace(item, lang), item.Server).details(),
		config, probeHistoryFields(lang, item.Probe),
	}
}

func probeHistoryFields(lang i18n.Language, probe model.Probe) []DetailField {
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
