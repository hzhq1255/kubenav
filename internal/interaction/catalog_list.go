package interaction

import (
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

const (
	CatalogListName = iota
	CatalogListNamespace
	CatalogListProbe
	CatalogListGroup
	CatalogListTags
	CatalogListVersion
	CatalogListAPI
	CatalogListColumnCount
)

type CatalogListColumnSpec struct {
	Label    string
	Min, Max int
}

var catalogListColumns = [CatalogListColumnCount]CatalogListColumnSpec{
	CatalogListName:      {"Name", 14, 28},
	CatalogListNamespace: {"Namespace", 10, 20},
	CatalogListProbe:     {"Status", 17, 36},
	CatalogListAPI:       {"API Server", 24, 56},
	CatalogListGroup:     {"Group", 8, 18},
	CatalogListTags:      {"Tags", 10, 28},
	CatalogListVersion:   {"Kubernetes version", 18, 28},
}

func CatalogListColumns() [CatalogListColumnCount]CatalogListColumnSpec { return catalogListColumns }

// CatalogValue 只返回可公开的目录值。状态列由调用方明确选用历史服务状态或可用性。
func CatalogValue(item environment.Item, col int, lang i18n.Language) string {
	switch col {
	case CatalogListName:
		return item.Name
	case CatalogListNamespace:
		return SelectorNamespace(item, lang)
	case CatalogListGroup:
		return item.Group
	case CatalogListTags:
		return strings.Join(item.Tags, ", ")
	case CatalogListVersion:
		return item.Probe.Version
	case CatalogListAPI:
		return kube.ServerOrigin(item.Server)
	default:
		panic("catalog column requires an explicit value")
	}
}

type CatalogValues [CatalogListColumnCount]string

func CatalogFields(item environment.Item, lang i18n.Language, status string) CatalogValues {
	var fields CatalogValues
	for col := range fields {
		if col == CatalogListProbe {
			fields[col] = status
		} else {
			fields[col] = CatalogValue(item, col, lang)
		}
	}
	return fields
}

func CatalogListStatusRole(status string) presentation.Role {
	switch status {
	case kube.ExternalAuth, kube.Forbidden, kube.Unverified:
		return presentation.Warning
	default:
		return ServiceRole(status)
	}
}

// CatalogAvailability 展示整体结论。历史服务状态仍由 Item.Status 提供给筛选和历史列。
func CatalogAvailability(item environment.Item, now time.Time, lang i18n.Language) (string, presentation.Role) {
	status := item.Status()
	if item.ConfigProblem != nil {
		return lang.Text(status), CatalogListStatusRole(status)
	}
	// 服务已响应但整体失败时，失败原因是身份认证。旧库缺失整体结论时保留服务状态。
	if item.Probe.Outcome == model.ProbeFailed && status == kube.Available {
		status = kube.Authentication
	}
	switch item.Availability(now) {
	case model.ProbePassed:
		return lang.Text(kube.Available), presentation.Success
	case model.ProbeFailed:
		if status == "not probed" {
			return lang.Text("unavailable"), presentation.Failure
		}
		return lang.Text(status), CatalogListStatusRole(status)
	default:
		if status == "not probed" {
			return lang.Text("unknown"), presentation.Plain
		}
		return lang.Format("last: %s", lang.Text(status)), CatalogListStatusRole(status)
	}
}
