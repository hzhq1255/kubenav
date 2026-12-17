package library

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func processStart(pid int) string {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || info == nil || int(info.Proc.P_pid) != pid {
		return ""
	}
	start := info.Proc.P_starttime
	return fmt.Sprintf("%d:%d", start.Sec, start.Usec)
}
