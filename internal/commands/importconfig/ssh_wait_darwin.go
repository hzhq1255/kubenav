package importconfig

import "golang.org/x/sys/unix"

func killSSHGroup(pid int) error {
	err := unix.Kill(-pid, unix.SIGKILL)
	if err != unix.EPERM {
		return err
	}
	// macOS 对只剩待回收进程的组也返回 EPERM。只在确认没有活成员时忽略。
	members, queryErr := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pid)
	if queryErr != nil {
		return err
	}
	for _, member := range members {
		if _, e := unix.Getpgid(int(member.Proc.P_pid)); e != unix.ESRCH {
			return err
		}
	}
	return nil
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
