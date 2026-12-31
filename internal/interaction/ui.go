package interaction

import (
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// CurrentSections 与 CurrentDetailFields 的分组顺序一致。
func CurrentSections() []string {
	return []string{"Active scope", "Kubernetes target", "Configuration sources"}
}

func EntrySections() []string {
	return []string{"Entry metadata", "Kubernetes target", "Configuration sources", "Probe history"}
}

// DetailRole 仅用于只读详情，不改变已有的状态和风险提示。
func DetailRole(f DetailField) presentation.Role {
	if f.Role != presentation.Plain || f.Value == "" {
		return f.Role
	}
	switch f.Label {
	case "Namespace", "API Server", "Managed entry", "Group":
		return presentation.Focus
	case "Context", "Activation", "Global default":
		return presentation.Heading
	}
	return f.Role
}

func ServiceRole(status string) presentation.Role {
	switch status {
	case kube.Available:
		return presentation.Success
	case "", "not probed":
		return presentation.Plain
	default:
		return presentation.Failure
	}
}

func IdentityRole(status string) presentation.Role {
	switch status {
	case "":
		return presentation.Plain
	case kube.Verified:
		return presentation.Success
	case kube.Authentication:
		return presentation.Failure
	default:
		return presentation.Warning
	}
}

// 字段是视图数据；样式和换行只由各端的渲染器决定。
type DetailField struct {
	Label, Value string
	Role         presentation.Role
}

func Field(label, value string) DetailField { return DetailField{Label: label, Value: value} }

func NamespaceLabel(lang i18n.Language, namespace string, implicit bool) string {
	if implicit {
		return lang.Text("default (implicit)")
	}
	return namespace
}
