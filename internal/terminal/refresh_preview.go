package terminal

import (
	"slices"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
)

func onlyRefreshItems(items []importconfig.ImportItem) bool {
	return len(items) > 0 && !slices.ContainsFunc(items, func(item importconfig.ImportItem) bool {
		return item.Action != catalog.ImportRefresh
	})
}

// 刷新展示受管条目及其保存的来源，而不是本次命令输入的别名或预填的管理信息。
func refreshPreview(l locale.Language, item importconfig.ImportItem) ([]detailField, []string) {
	diff := item.Refresh
	fields := []detailField{field("Context", item.Context), field("ID", item.ExistingID)}
	if diff.Source.Kind == string(importconfig.SSHHost) {
		fields = append(fields, field("SSH host", diff.Source.Locator), field("Source path", diff.Source.Path))
	} else {
		fields = append(fields, field("Source path", diff.Source.Locator))
	}
	global := "Does not reference this file"
	if diff.GlobalDefault {
		global = "References this file"
	}
	fields = append(fields,
		field("API Server before", diff.Before.Server),
		field("API Server after", diff.After.Server),
		field("Namespace before", namespaceLabel(l, diff.Before.Namespace, diff.Before.NamespaceImplicit)),
		field("Namespace after", namespaceLabel(l, diff.After.Namespace, diff.After.NamespaceImplicit)),
		field("Global default", l.Text(global)),
	)
	if len(item.Dependencies) > 0 {
		fields = append(fields, field("Dependencies", l.Dependencies(item.Dependencies)))
	}
	var notes []string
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
