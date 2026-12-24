package terminal

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const getTermiosRequest = unix.TIOCGETA

// Darwin 的 <sys/signal.h> 定义 sigset_t 为 uint32，掩码操作依次为 1、2、3。
type shellSignalMask uint32

const (
	shellBlock   = 1
	shellUnblock = 2
	shellSetMask = 3
)

func (m *shellSignalMask) blockTTOU() { *m |= 1 << (unix.SIGTTOU - 1) }

// x/sys/unix 在 Darwin 只提供系统调用号。__pthread_sigmask 只改调用线程；
// 内核在调用期间同步复制两个 sigset_t，不保留指针。nil 表示不设置或不取旧值。
func shellThreadMask(how uintptr, set, old *shellSignalMask) error {
	_, _, errno := syscall.RawSyscall(unix.SYS___PTHREAD_SIGMASK, how,
		uintptr(unsafe.Pointer(set)), uintptr(unsafe.Pointer(old)))
	if errno != 0 {
		return errno
	}
	return nil
}
