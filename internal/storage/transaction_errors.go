package storage

import (
	"errors"
	"fmt"
)

var (
	ErrTemporaryDirectory  = errors.New("invalid temporary directory for KUBECONFIG")
	ErrInvalidLock         = errors.New("invalid lock file")
	ErrInvalidManifest     = errors.New("invalid library transaction manifest")
	ErrTransactionFile     = errors.New("invalid library transaction file")
	ErrTransactionMismatch = errors.New("library transaction does not match the database token")
	ErrCommitUnknown       = errors.New("library commit outcome could not be recovered")
	ErrTransactionToken    = errors.New("invalid library transaction token")
	ErrTransactionConflict = errors.New("managed config differs from both transaction states")
	ErrStageConfig         = errors.New("cannot stage existing config")
	ErrUntrackedConfig     = errors.New("untracked config file already exists")
	ErrInstallConfig       = errors.New("cannot install staged config")
	ErrMissingEntry        = errors.New("entry does not exist")
	ErrExistingDigest      = errors.New("invalid existing entry digest")
	ErrAdoptDigest         = errors.New("adopted digest does not match current file")
	ErrRefreshDigest       = errors.New("managed refresh catalog digest changed")
	ErrTags                = errors.New("invalid library tags")
	ErrLegacyProbe         = errors.New("legacy snapshot cannot preserve probe outcome")
	ErrIntegrity           = errors.New("invalid library database integrity")
	ErrBackupV1            = errors.New("v1 library requires a verified migration backup")
	ErrBackupV2            = errors.New("v2 library requires a verified migration backup")
)

// MigrationBackupError 保留本地生成的备份目标及底层错误。
type MigrationBackupError struct {
	path  string
	cause error
}

func (e *MigrationBackupError) Error() string {
	return fmt.Sprintf("pre-migration backup %q: %v", e.path, e.cause)
}

func (e *MigrationBackupError) Unwrap() error { return e.cause }
func (e *MigrationBackupError) Path() string  { return e.path }
