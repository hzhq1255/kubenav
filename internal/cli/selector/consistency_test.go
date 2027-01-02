package selector

import (
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestCatalogAndPickerSearch(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a0b0c", Name: "Alpha", Group: "华东", Tags: []string{"billing", "prod"}}, Namespace: "payments"},
		{Entry: model.Entry{ID: "d0e0f", Name: "Beta", Group: "华东", Tags: []string{"billing"}}},
	}
	for _, tc := range []struct{ query, catalog, picker string }{
		{"华东 BILL", "Alpha Beta", "Alpha Beta"},
		{" billing  PROD ", "Alpha", "Alpha"},
		{"payments", "", "Alpha"},
		{"apa", "Alpha", ""},
		{"abc", "Alpha", ""},
		{"missing", "", ""},
	} {
		var names []string
		for _, item := range (environment.Filter{Query: tc.query}).Apply(rows) {
			names = append(names, item.Name)
		}
		v := selectorView{rows: rows}
		v.filter(tc.query)
		var selected []string
		for _, index := range v.visible {
			selected = append(selected, rows[index].Name)
		}
		if strings.Join(names, " ") != tc.catalog || strings.Join(selected, " ") != tc.picker {
			t.Errorf("%s：目录 %v，选择器 %v", tc.query, names, selected)
		}
	}
}

func TestSharedCatalogColumnsAndSummary(t *testing.T) {
	item := environment.Item{
		Entry:  model.Entry{Name: "华东", Context: "ctx", Group: "prod", Tags: []string{"blue"}, Probe: model.Probe{Version: "v1.31"}},
		Server: "https://test.invalid:6443/private", NamespaceImplicit: true, User: "operator",
	}
	v := selectorView{lang: i18n.English, rows: []environment.Item{item}}
	v.filter("")
	v.layout(240)
	var labels []string
	for _, col := range v.columns {
		labels = append(labels, col.label)
	}
	if !slices.Equal(labels, []string{"Name", "Namespace", "Group", "Tags", "Kubernetes version", "API Server", "Context"}) {
		t.Fatalf("宽屏列序 %v", labels)
	}
	values := interaction.CatalogFields(item, v.lang, "not probed")
	for _, col := range v.columns {
		if col.label != "Context" && values[col.order] != col.value(item) {
			t.Errorf("选择器与目录的 %s 不一致", col.label)
		}
	}
	target := interaction.TargetSummary(item, v.lang)
	if target.Server.Value != "https://test.invalid:6443" || target.Namespace.Value != "default" ||
		!slices.Contains(v.selectedFields(), target.Server) || !slices.Contains(v.selectedFields(), target.User) {
		t.Errorf("目标详情不完整或泄漏路径：%v", v.selectedFields())
	}
}
