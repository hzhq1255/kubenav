package importconfig

import (
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func killSSHGroup(pid int) error { return unix.Kill(-pid, unix.SIGKILL) }

func reapSSHGroup(cmd *exec.Cmd) bool {
	pid := cmd.Process.Pid
	// Linux 的组存在性检查也计入僵尸。先回收组长，此后只查询，不再终止进程。
	_ = cmd.Wait()
	if cmd.ProcessState == nil {
		return false
	}
	return waitSSHGroupEmpty(func(deadline time.Time) (bool, error) {
		err := unix.Kill(-pid, 0)
		if err == unix.ESRCH {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		return sshProcGroupEmpty("/proc", pid, unix.Getpgid, deadline)
	})
}

// WNOWAIT 保留退出状态，直到进程组清理后再由 cmd.Wait 回收。
func waitSSHExit(pid int) {
	var info unix.Siginfo
	for unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR {
	}
}
