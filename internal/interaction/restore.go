package interaction

import (
	"fmt"
	"maps"
	"slices"

	"github.com/hzhq1255/kubenav/internal/backup"
)

// RestoreFields 的样例只取自通过校验的暂存库。管道保留原有字段。
func RestoreFields(preview backup.RestorePreview, showNames bool) []DetailField {
	fields := []DetailField{Field("Target library", preview.Target), Field("Entries", fmt.Sprint(preview.Count))}
	if showNames {
		for _, name := range preview.Names {
			fields = append(fields, Field("Entry sample", name))
		}
	}
	for _, dependency := range slices.Sorted(maps.Keys(preview.Dependencies)) {
		fields = append(fields, Field(dependency, fmt.Sprint(preview.Dependencies[dependency])))
	}
	return fields
}
