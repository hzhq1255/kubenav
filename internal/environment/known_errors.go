package environment

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/storage"
)

var (
	errNoSelection    = errors.New("no entries selected for batch edit")
	errDuplicateEntry = errors.New("duplicate entry ID in batch edit")
	errBatchFields    = errors.New("batch edit can only change groups and tags")
	errAmbiguousName  = errors.New("ambiguous name; specify an entry ID")
	ErrNoMatch        = errors.New("no matching entries")
)

// KnownError 仅识别本包定义的固定原因，不采用下游错误的文本。
func KnownError(err error) error {
	switch err {
	case ErrEntryMissing,
		ErrMetadataChanged,
		ErrTagConflict,
		errNoSelection,
		errDuplicateEntry,
		errBatchFields,
		errAmbiguousName,
		ErrNoMatch:
		return err
	}
	return storage.LibraryError(err)
}

// LibraryOperation 返回可报告的存储操作及是否允许附加锁文件校验原因。
func LibraryOperation(err error) (reason error, lock bool) {
	switch err {
	case storage.ErrInvalidLock:
		return err, true
	case storage.ErrCommitUnknown, storage.ErrStageConfig, storage.ErrInstallConfig:
		return err, false
	}
	return nil, false
}

func MigrationBackupPath(err error) (string, bool) {
	for err != nil {
		if failure, ok := err.(*storage.MigrationBackupError); ok {
			return failure.Path(), true
		}
		err = errors.Unwrap(err)
	}
	return "", false
}
