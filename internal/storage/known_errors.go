package storage

import "errors"

var (
	errLibraryMissing    = errors.New("library does not exist")
	errDigestMismatch    = errors.New("managed config digest mismatch")
	errConfigSize        = errors.New("managed config exceeds 16 MiB")
	errFileMode          = errors.New("library file must be regular and mode 0600")
	errDirectoryMode     = errors.New("library directory must be a real directory and mode 0700")
	errSessionOwner      = errors.New("session owner changed")
	errRecoveryRequired  = errors.New("library needs recovery")
	errActiveSessions    = errors.New("close active sessions before upgrading the library")
	errRestoreFiles      = errors.New("directory entries and credential files do not match")
	errNonemptyLibrary   = errors.New("restore target library is not empty")
	errNonemptyDirectory = errors.New("restore target directory contains existing files")
	errDatabaseVersion   = errors.New("unsupported library database format or version")
	errInvalidSchema     = errors.New("invalid library schema")
	errIncompleteSchema  = errors.New("incomplete library schema")
	errSnapshotIntegrity = errors.New("invalid library snapshot integrity")
	errRootDirectory     = errors.New("filesystem root cannot be the library")
	errPendingDatabase   = errors.New("library database is missing with a pending transaction")
	errMissingDatabase   = errors.New("library database is missing with existing configs")
)

// LibraryError 仅识别本包定义的固定原因，不采用下游错误的文本。
func LibraryError(err error) error {
	switch err {
	case ErrTemporaryDirectory, ErrInvalidManifest, ErrTransactionFile, ErrTransactionMismatch,
		ErrTransactionToken, ErrTransactionConflict, ErrUntrackedConfig, ErrMissingEntry,
		ErrExistingDigest, ErrAdoptDigest, ErrRefreshDigest, ErrTags, ErrLegacyProbe,
		ErrIntegrity, ErrBackupV1, ErrBackupV2,
		errLibraryMissing,
		errDigestMismatch,
		errConfigSize,
		errFileMode,
		errDirectoryMode,
		errSessionOwner,
		errCopyIdentity,
		errRecoveryRequired,
		errActiveSessions,
		errRestoreFiles,
		errNonemptyLibrary,
		errNonemptyDirectory,
		errDatabaseVersion,
		errInvalidSchema,
		errIncompleteSchema,
		errSnapshotIntegrity,
		errRootDirectory,
		errPendingDatabase,
		errMissingDatabase:
		return err
	}
	return nil
}
