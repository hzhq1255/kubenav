package importing

import "errors"

// 次要原因只供内部追踪，不能把读取错误或控制目录路径拼入主错误文本。
type sourceFailure struct {
	primary, secondary error
}

func (e *sourceFailure) Error() string   { return e.primary.Error() }
func (e *sourceFailure) Unwrap() []error { return []error{e.primary, e.secondary} }

func withCause(primary, secondary error) error {
	if secondary == nil {
		return primary
	}
	return &sourceFailure{primary, secondary}
}

var (
	errMultipleMatches   = errors.New("multiple entries match the import source and context")
	errNoLegacyFiles     = errors.New("no legacy config-* files found")
	errUnknownSource     = errors.New("unknown source")
	errOpenFile          = errors.New("cannot open file")
	errUnsupportedSource = errors.New("This entry has no supported import source.")
	errSSHPath           = errors.New("invalid SSH path; use an absolute path or a path relative to the remote home")
	errSSHDestination    = errors.New("invalid SSH destination; use an OpenSSH host alias, address or user@host")
	errSSHFile           = errors.New("SSH path must specify a file")
	errSSHExecutable     = errors.New("OpenSSH client executable not found")
	errRemoteExec        = errors.New("relative remote exec command is not portable; use a PATH command or an absolute path")
	errRemoteSize        = errors.New("remote file exceeds 16 MiB")
	errSSHTimeout        = errors.New("SSH read timed out")
	errSSHInteractive    = errors.New("SSH authentication requires an interactive terminal")
	errSSHForeground     = errors.New("cannot restore SSH foreground process group")
	errControlDirectory  = errors.New("cannot create private SSH control directory")
	errControlStart      = errors.New("cannot start SSH control connection")
	errProxyStop         = errors.New("cannot stop SSH proxy processes")
	errSSHConnection     = errors.New("SSH connection failed; check host, authentication and host key")
	errControlExit       = errors.New("SSH control process did not exit")
	errControlRemove     = errors.New("cannot remove private SSH control directory")
)

// KnownError 仅识别本包定义的固定原因，不采用下游错误的文本。
func KnownError(err error) error {
	switch err {
	case errMultipleMatches,
		errNoLegacyFiles,
		errUnknownSource,
		errOpenFile,
		errUnsupportedSource,
		errStaleImport,
		ErrRepairNotNeeded,
		errSSHRead,
		errSSHPath,
		errSSHDestination,
		errSSHFile,
		errSSHExecutable,
		errRemoteExec,
		errRemoteSize,
		errSSHTimeout,
		errSSHInteractive,
		errSSHForeground,
		errControlDirectory,
		errControlStart,
		errProxyStop,
		errSSHConnection,
		errControlExit,
		errControlRemove:
		return err
	}
	return nil
}
