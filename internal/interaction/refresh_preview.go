package interaction

import (
	"slices"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/importing"
)

func OnlyRefreshItems(items []importing.ImportItem) bool {
	return len(items) > 0 && !slices.ContainsFunc(items, func(item importing.ImportItem) bool {
		return item.Action != importing.ImportRefresh
	})
}

// 刷新展示受管条目及其保存的来源，而不是本次命令输入的别名或预填的管理信息。
func RefreshPreview(l i18n.Language, item importing.ImportItem) ([]DetailField, []string) {
	return refreshPreview(l, item, false)
}

// RefreshChangesFirst 保留完整预览，在滚动窗口先列出连接目标变化。
func RefreshChangesFirst(l i18n.Language, item importing.ImportItem) ([]DetailField, []string) {
	return refreshPreview(l, item, true)
}

func refreshPreview(l i18n.Language, item importing.ImportItem, changesFirst bool) ([]DetailField, []string) {
	diff := item.Refresh
	fields := []DetailField{Field("Context", item.Context), Field("ID", item.ExistingID)}
	if diff.Source.Kind == string(importing.SSHHost) {
		fields = append(fields, Field("SSH host", diff.Source.Locator), Field("Source path", diff.Source.Path))
	} else {
		fields = append(fields, Field("Source path", diff.Source.Locator))
	}
	global := "Does not reference this file"
	if diff.GlobalDefault {
		global = "References this file"
	}
	addresses := []DetailField{
		Field("API Server before", diff.Before.Server),
		Field("API Server after", diff.After.Server),
	}
	if changesFirst {
		fields = append(addresses, fields...)
	} else {
		fields = append(fields, addresses...)
	}
	fields = append(fields,
		Field("Namespace before", NamespaceLabel(l, diff.Before.Namespace, diff.Before.NamespaceImplicit)),
		Field("Namespace after", NamespaceLabel(l, diff.After.Namespace, diff.After.NamespaceImplicit)),
		Field("Global default", l.Text(global)),
	)
	if len(item.Dependencies) > 0 {
		fields = append(fields, Field("Dependencies", l.Dependencies(item.Dependencies)))
	}
	var notes []string
	if diff.Before.NamespaceImplicit != diff.After.NamespaceImplicit {
		if diff.After.NamespaceImplicit {
			notes = append(notes, l.Text("The namespace setting will be cleared."))
		} else if diff.After.Namespace == "default" {
			notes = append(notes, l.Text("The namespace will be set to default."))
		}
	}
	if diff.PathChanged {
		notes = append(notes, l.Text("The API Server path will change."))
	}
	if diff.AffectsShared {
		notes = append(notes, l.Text("Terminals that directly reference this file will use the updated configuration."))
	}
	notes = append(notes, l.Text("Existing shell and run copies stay unchanged."), l.Text("Keeps the entry ID and management info."))
	if diff.ClearsHistory {
		notes = append(notes, l.Text("Refreshing clears the previous probe result."))
	}
	return fields, notes
}
