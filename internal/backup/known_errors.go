package backup

import "errors"

var (
	errBackupSize       = errors.New("unexpected file size while writing backup")
	ErrSnapshot         = errors.New("invalid SQLite snapshot")
	errFormatVersion    = errors.New("unsupported backup format version")
	errOutputExists     = errors.New("backup output already exists")
	errManifestSize     = errors.New("backup manifest exceeds 4 MiB")
	errInvalidConfig    = errors.New("directory entry has an invalid kubeconfig")
	errConfigChanged    = errors.New("config changed during backup")
	errManifestPath     = errors.New("backup manifest contains an invalid path or checksum")
	errDuplicatePath    = errors.New("backup manifest contains duplicate paths")
	errArchiveSize      = errors.New("invalid file size or backup exceeds 512 MiB")
	errMissingSnapshot  = errors.New("backup has no SQLite snapshot")
	errFileMode         = errors.New("backup must be a regular private file (use chmod 600)")
	errCompressedSize   = errors.New("compressed backup exceeds size limit")
	errGzip             = errors.New("invalid gzip backup")
	errMissingManifest  = errors.New("missing or invalid backup manifest")
	errManifest         = errors.New("invalid backup manifest")
	errMember           = errors.New("invalid member in backup archive")
	errUnexpectedMember = errors.New("backup member is unexpected, duplicated or has the wrong size")
	errMissingFiles     = errors.New("backup is missing files")
	errChecksum         = errors.New("invalid gzip checksum or trailing archive content")
	errTrailingData     = errors.New("trailing data after gzip backup")
	errMemberChecksum   = errors.New("backup member checksum mismatch")
	errSnapshotFiles    = errors.New("snapshot entries and credential files do not match")
	errSnapshotChecksum = errors.New("snapshot entry and credential checksum do not match")
	errSnapshotConfig   = errors.New("snapshot entry has an invalid kubeconfig")
)

// KnownError 仅识别本包定义的固定原因，不采用下游错误的文本。
func KnownError(err error) error {
	switch err {
	case errBackupSize, errFormatVersion,
		errOutputExists,
		errManifestSize,
		errInvalidConfig,
		errConfigChanged,
		errManifestPath,
		errDuplicatePath,
		errArchiveSize,
		errMissingSnapshot,
		errFileMode,
		errCompressedSize,
		errGzip,
		errMissingManifest,
		errManifest,
		errMember,
		errUnexpectedMember,
		errMissingFiles,
		errChecksum,
		errTrailingData,
		errMemberChecksum,
		errSnapshotFiles,
		errSnapshotChecksum,
		errSnapshotConfig:
		return err
	}
	return nil
}
