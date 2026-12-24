package importconfig

import (
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func killSSHGroup(pid int) error {
	err := unix.Kill(-pid, unix.SIGKILL)
	// 只剩僵尸时也会返回 EPERM，交由回收前的组成员检查确认。
	if err == unix.EPERM {
		return nil
	}
	return err
}

func reapSSHGroup(cmd *exec.Cmd) bool {
	// 保留组长 PID，只查询本次组。SZOMB 来自 Darwin sys/proc.h。
	const zombie = 5
	empty := waitSSHGroupEmpty(func(time.Time) (bool, error) {
		members, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", cmd.Process.Pid)
		if err != nil {
			return false, err
		}
		for _, member := range members {
			if member.Proc.P_stat != zombie {
				return false, nil
			}
		}
		return true, nil
	})
	_ = cmd.Wait()
	return empty && cmd.ProcessState != nil
}

// NOTE_EXIT 只通知进程退出，不消耗 cmd.Wait 所需的退出状态。
func waitSSHExit(pid int) {
	kq, err := unix.Kqueue()
	if err != nil {
		return
	}
	defer unix.Close(kq)
	unix.CloseOnExec(kq)
	watch := unix.Kevent_t{Ident: uint64(pid), Filter: unix.EVFILT_PROC, Flags: unix.EV_ADD | unix.EV_ONESHOT, Fflags: unix.NOTE_EXIT}
	var event [1]unix.Kevent_t
	for {
		_, err := unix.Kevent(kq, []unix.Kevent_t{watch}, event[:], nil)
		if err != unix.EINTR {
			return
		}
	}
}
