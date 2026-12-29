package interaction_test

import (
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestRefreshPreviewUsesStoredSSHSource(t *testing.T) {
	item := importing.ImportItem{
		Action: importing.ImportRefresh, Context: "prod", ExistingID: "selected",
		Metadata: model.Metadata{Name: "alias"},
		Refresh: importing.RefreshDiff{
			Source:      model.Source{Kind: string(importing.SSHHost), Locator: "stored", Path: "link/../config"},
			PathChanged: true, ClearsHistory: true,
		},
	}
	fields, notes := interaction.RefreshPreview(locale.English, item)
	for _, want := range []interaction.DetailField{
		{Label: "ID", Value: "selected"},
		{Label: "SSH host", Value: "stored"},
		{Label: "Source path", Value: "link/../config"},
	} {
		if !slices.Contains(fields, want) {
			t.Errorf("预览缺少保存的目标或来源：%+v", want)
		}
	}
	if !slices.Contains(notes, "The API Server path will change.") ||
		!slices.Contains(notes, "Refreshing clears the previous probe result.") {
		t.Fatalf("刷新风险提示不完整：%v", notes)
	}
}
