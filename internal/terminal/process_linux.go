package terminal

import "golang.org/x/sys/unix"

const getTermiosRequest = unix.TCGETS

type shellSignalMask unix.Sigset_t

const (
	shellBlock   = unix.SIG_BLOCK
	shellUnblock = unix.SIG_UNBLOCK
	shellSetMask = unix.SIG_SETMASK
)

func (m *shellSignalMask) blockTTOU() { m.Val[0] |= 1 << (unix.SIGTTOU - 1) }

func shellThreadMask(how int, set, old *shellSignalMask) error {
	return unix.PthreadSigmask(how, (*unix.Sigset_t)(set), (*unix.Sigset_t)(old))
}
