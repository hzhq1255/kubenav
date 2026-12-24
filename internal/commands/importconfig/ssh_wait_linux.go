package importconfig

import "golang.org/x/sys/unix"

func killSSHGroup(pid int) error { return unix.Kill(-pid, unix.SIGKILL) }

// WNOWAIT 保留退出状态，直到进程组清理后再由 cmd.Wait 回收。
func waitSSHExit(pid int) {
	var info unix.Siginfo
	for unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR {
	}
}
