package interaction

import (
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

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

func NamespaceLabel(lang locale.Language, namespace string, implicit bool) string {
	if implicit {
		return lang.Text("default (implicit)")
	}
	return namespace
}
