package interaction

import (
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

const (
	RepairQuestion      = "Replace the damaged config?"
	RepairRescueWarning = "The rescue copy contains unencrypted credentials and is not a library backup."
)

func RepairFields(lang locale.Language, preview importing.RepairPreview) []DetailField {
	fault := ""
	switch preview.Fault {
	case importing.RepairInvalidConfig:
		fault = lang.Text("Invalid kubeconfig")
	case importing.RepairContextMismatch:
		fault = lang.Text("Context does not match the entry")
	case importing.RepairInvalidReferences:
		fault = lang.Text("Invalid kubeconfig references")
	}
	return []DetailField{
		Field("Name", preview.Name), Field("ID", preview.ID), Field("Context", preview.Context),
		{"Config problem", fault, presentation.Warning},
		Field("New API origin", preview.Server), Field("Namespace", preview.Namespace),
		Field("Original rescue path", preview.BackupPath),
	}
}

func RepairNotes(preview importing.RepairPreview) []string {
	var notes []string
	if preview.AffectsShared {
		notes = append(notes, "Direct users of the shared file will see the replacement. The default link and KUBECONFIG will not change.")
	}
	if preview.ClearsProbe {
		notes = append(notes, "Probe history for this entry will be cleared.")
	}
	return notes
}

func RepairPreviewError(err error) error {
	switch {
	case Cancelled(err):
		return CancellationError(err)
	case errs.Primary(err) == importing.ErrRepairNotNeeded:
		return errs.Wrap(err, importing.ErrRepairNotNeeded.Error())
	default:
		// 预览可能收到包含路径或 YAML 输入的下游诊断。只向界面返回安全说明。
		return errs.Wrap(err, "cannot preview repair; check the full ID and use a readable local kubeconfig with the original context")
	}
}

func RepairCommitError(err error) error {
	return errs.Wrap(err, "cannot commit repair; the entry or file may have changed, or the rescue copy or replacement could not be saved")
}
