package interaction

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

// 只展开主操作明确允许展示的下层原因；其他原因留在错误链中。
func domainDiagnostic(err error) error {
	if path, ok := environment.MigrationBackupPath(err); ok {
		return errs.Wrapf(err, "pre-migration backup %q", path)
	}
	primary := errs.Primary(err)
	switch primary {
	case model.ErrIdentity, model.ErrRequired, model.ErrMetadata, model.ErrTag,
		model.ErrProbeOutcome, model.ErrProbeTime, activation.ErrDefaultSync, backup.ErrSnapshot:
		return errs.Wrap(err, primary.Error())
	case environment.ErrInvalidManaged:
		if detail := kube.ConfigError(detailOf(err, primary)); detail != nil {
			return errs.Wrapf(err, "managed entry is no longer a valid kubeconfig: %s", MessageKey(detail.Error()))
		}
		return errs.Wrap(err, primary.Error())
	}
	if reason, lock := environment.LibraryOperation(primary); reason != nil {
		if lock {
			if detail := environment.KnownError(detailOf(err, primary)); detail != nil {
				return errs.Wrapf(err, "invalid lock file: %s", MessageKey(detail.Error()))
			}
		}
		return errs.Wrap(err, reason.Error())
	}
	return err
}

func detailOf(err, primary error) error {
	for err != nil {
		if group, ok := err.(interface{ Unwrap() []error }); ok {
			items := group.Unwrap()
			if len(items) == 2 && items[0] == primary {
				return items[1]
			}
			return nil
		}
		err = errors.Unwrap(err)
	}
	return nil
}
