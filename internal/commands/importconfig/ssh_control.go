package importconfig

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// SSHHandoff 仅由确认可交互的终端提供。同步调用一次 connect，控制终端描述符
// 只在调用期间借给启动器切换前台进程组，应用不从中读取认证输入。
type SSHHandoff func(ctx context.Context, connect func(ttyFD int) error) error

type sshControl struct {
	dir       string
	process   *os.Process
	done      chan struct{}
	killOnce  sync.Once
	groupErr  error
	closeOnce sync.Once
	closeErr  error
}

// ssh 和 host 由 sshSource 查找、校验。调用方在来源读取结束时负责 Close。
func openSSHControl(ctx context.Context, ssh, host string, handoff SSHHandoff) (*sshControl, error) {
	if handoff == nil {
		return nil, errors.New("SSH authentication requires an interactive terminal")
	}
	var control *sshControl
	err := handoff(ctx, func(ttyFD int) (err error) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ttyFD >= 0 {
			group, e := unix.IoctlGetInt(ttyFD, unix.TIOCGPGRP)
			if e != nil || group != unix.Getpgrp() {
				return errors.New("SSH authentication requires an interactive terminal")
			}
			// 建连失败时先回收仍在读终端的进程，再把前台交还给调用者。
			defer func() {
				if restoreSSHForeground(ttyFD, group) != nil {
					err = errors.New("cannot restore SSH foreground process group")
				}
			}()
		}
		// OpenSSH 还要在套接字名后追加随机后缀。避免长路径和 ControlPath 展开。
		root := os.TempDir()
		if len(root) > 64 || strings.ContainsAny(root, "%$~") {
			root = "/tmp"
		}
		dir, err := os.MkdirTemp(root, "kn-")
		if err != nil {
			return errors.New("cannot create private SSH control directory")
		}
		c := &sshControl{dir: dir, done: make(chan struct{})}
		if err := c.connect(ctx, ssh, host, ttyFD); err != nil {
			// 交还终端前必须停止仍在等待输入的认证进程。
			return errors.Join(err, c.Close())
		}
		control = c
		return nil
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if control != nil {
			err = errors.Join(err, control.Close())
		}
		return nil, err
	}
	if control == nil {
		return nil, context.Canceled
	}
	return control, nil
}

func sshEnvironment() []string {
	return append(os.Environ(), "SSH_ASKPASS_REQUIRE=never", "SSH_ASKPASS=")
}

const sshNoFork = "-oForkAfterAuthentication=no"

// -V 在解析命令行选项后直接退出，不指定主机，也不读取用户配置。
// 不能用 IgnoreUnknown 兼容旧版，否则会覆盖用户自己的忽略名单。
func supportsSSHNoFork(ctx context.Context, ssh string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	probe := exec.CommandContext(ctx, ssh, sshNoFork, "-V")
	probe.Env = sshEnvironment()
	probe.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err := probe.Run()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err == nil {
		return true, nil
	}
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 255 {
		return false, nil
	}
	return false, errors.New("cannot start SSH control connection")
}

func (c *sshControl) connect(ctx context.Context, ssh, host string, ttyFD int) error {
	supported, err := supportsSSHNoFork(ctx, ssh)
	if err != nil {
		return err
	}
	// 主机信任、跳板和认证由 OpenSSH 按用户配置处理。
	args := []string{"-M", "-N", "-T", "-S", c.dir + "/m", "-oControlPersist=no",
		"-oClearAllForwardings=yes", "-oPermitLocalCommand=no", "-oAddKeysToAgent=no",
		"-oConnectTimeout=10"}
	if supported {
		args = append(args, sshNoFork)
	}
	cmd := exec.Command(ssh, append(args, "--", host)...)
	cmd.Env = sshEnvironment()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if ttyFD >= 0 {
		// 在 exec 前切到独立前台组，避免代理先读终端而收到 SIGTTIN。
		cmd.SysProcAttr.Foreground, cmd.SysProcAttr.Ctty = true, ttyFD
	}
	if err := cmd.Start(); err != nil {
		return errors.New("cannot start SSH control connection")
	}
	c.process = cmd.Process
	go func() {
		// 先观察退出，保留组长 PID 到唯一的组信号发出，再按平台确认代理退出。
		waitSSHExit(cmd.Process.Pid)
		c.killGroup()
		if !reapSSHGroup(cmd) {
			c.groupErr = errors.New("cannot stop SSH proxy processes")
		}
		close(c.done)
	}()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.done:
			// 认证期间只有 SSH 前台进程组直接收到 Ctrl-C。
			if cmd.ProcessState != nil && cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() == syscall.SIGINT {
				return context.Canceled
			}
			return errors.New("SSH connection failed; check host, authentication and host key")
		case <-tick.C:
			if _, err := os.Lstat(c.dir + "/m"); err != nil {
				continue
			}
			args := append(c.readOptions(), "-O", "check", "--", host)
			check := exec.CommandContext(ctx, ssh, args...)
			check.Env = sshEnvironment()
			if check.Run() == nil {
				return ctx.Err()
			}
		}
	}
}

func restoreSSHForeground(fd, group int) error {
	// 从后台收回终端时，内核默认会向调用组发送 SIGTTOU。仅在 ioctl 期间忽略。
	if !signal.Ignored(syscall.SIGTTOU) {
		signal.Ignore(syscall.SIGTTOU)
		defer signal.Reset(syscall.SIGTTOU)
	}
	return unix.IoctlSetPointerInt(fd, unix.TIOCSPGRP, group)
}

// 复用时不再加载用户配置。仅指定 -S 和 BatchMode 仍可能在断线后免密直连。
func (c *sshControl) readOptions() []string {
	return []string{"-F", os.DevNull, "-S", c.dir + "/m", "-oBatchMode=yes", "-oProxyCommand=/usr/bin/false"}
}

// Setpgid 为主进程建立同号独立组。退出监听和超时升级共用这一次信号，
// 唯一的 Wait 必须在它完成后才能回收组长，后续 Close 不会再使用旧 PID。
func (c *sshControl) killGroup() {
	c.killOnce.Do(func() {
		pid := c.process.Pid
		if pid <= 1 || pid == unix.Getpgrp() {
			c.groupErr = errors.New("cannot stop SSH proxy processes")
			return
		}
		if err := killSSHGroup(pid); err != nil && err != syscall.ESRCH {
			c.groupErr = errors.New("cannot stop SSH proxy processes")
		}
	})
}

// 在 Close 的第二段等待内确认组内没有活进程。查询失败不能当作已退出。
func waitSSHGroupEmpty(empty func(time.Time) (bool, error)) bool {
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		done, err := empty(deadline)
		if err != nil || done {
			return err == nil && done
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func (c *sshControl) Close() error {
	c.closeOnce.Do(func() {
		if c.process != nil {
			// 先让 OpenSSH 恢复终端；逾期直接终止整组，不依赖 Wait 返回。
			_ = c.process.Signal(syscall.SIGTERM)
			select {
			case <-c.done:
			case <-time.After(time.Second):
				c.killGroup()
				select {
				case <-c.done:
				case <-time.After(time.Second):
					c.closeErr = errors.New("SSH control process did not exit")
					return
				}
			}
			c.closeErr = c.groupErr
		}
		if err := os.RemoveAll(c.dir); err != nil {
			c.closeErr = errors.New("cannot remove private SSH control directory")
		}
	})
	return c.closeErr
}
