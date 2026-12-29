package interaction

import (
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

const (
	CatalogListName = iota
	CatalogListNamespace
	CatalogListProbe
	CatalogListAPI
	CatalogListGroup
	CatalogListTags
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
}

func CatalogListColumns() [CatalogListColumnCount]CatalogListColumnSpec { return catalogListColumns }

func CatalogListStatusRole(status string) presentation.Role {
	switch status {
	case kube.ExternalAuth, kube.Forbidden, kube.Unverified:
		return presentation.Warning
	default:
		return ServiceRole(status)
	}
}
