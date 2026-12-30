package activation

import "errors"

var (
	ErrActiveContext    = errors.New("managed entry context does not match the active config; re-import or switch to another entry")
	errDefaultNotLink   = errors.New("default kubeconfig is not a symlink; preserve or move it yourself before switching")
	errDefaultReplaced  = errors.New("default kubeconfig changed to a non-symlink; refusing to overwrite")
	errSerializeManaged = errors.New("cannot serialize managed kubeconfig")
	errDefaultEntry     = errors.New("this entry is the global default; switch it before deleting")
	errRemovalChanged   = errors.New("entry changed after preview; re-run rm")
	errBecameDefault    = errors.New("this entry became the global default; switch it before deleting")
	errNestedShell      = errors.New("cannot start shell inside run")
	errSwitchChanged    = errors.New("switch target changed; select it again")
)

// KnownError 仅识别本包定义的固定原因，不采用下游错误的文本。
func KnownError(err error) error {
	switch err {
	case ErrActiveContext, errDefaultNotLink,
		errDefaultReplaced,
		errNotManaged,
		ErrSourceChanged,
		errNamespaceChanged,
		errSerializeManaged,
		errDefaultEntry,
		errRemovalChanged,
		errBecameDefault,
		errConflict,
		errNestedShell,
		errSwitchChanged:
		return err
	}
	return nil
}
