package interaction

import (
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// CLI 在摘要和末尾警告之间逐条输出路径，全屏将字段和提示分组绘制。
type RemovalDetails struct {
	Summary     []presentation.Note
	Paths       []DetailField
	OtherShells presentation.Note
}

// RemovalReferences 仅用于允许删除的预览，阻断时不能声称全局默认未引用。
func RemovalReferences(l locale.Language, preview activation.RemovalPreview) RemovalDetails {
	details := RemovalDetails{
		Summary:     []presentation.Note{{Text: l.Text("Global default: not referenced"), Role: presentation.Plain}},
		OtherShells: presentation.Note{Text: l.Text("Other shells may still reference this config; they cannot be checked here."), Role: presentation.Warning},
	}
	if preview.Copies > 0 {
		details.Summary = append(details.Summary, presentation.Note{
			Text: l.Text("Active sessions will keep using their copies after deletion."), Role: presentation.Warning,
		})
	}
	for _, ref := range preview.References {
		label := "Referenced by this session's KUBECONFIG"
		if ref.Err != nil {
			label = "Could not check KUBECONFIG path"
		}
		details.Paths = append(details.Paths, DetailField{Label: label, Value: ref.Path, Role: presentation.Warning})
	}
	return details
}
