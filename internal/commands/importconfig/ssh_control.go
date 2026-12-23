package importconfig

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// SSHHandoff 仅由确认可交互的终端提供。交出前台后同步调用一次 connect，
// 恢复终端后再返回。取消、建连或恢复失败都应返回错误。
type SSHHandoff func(ctx context.Context, connect func() error) error

type sshControl struct {
	dir       string
	process   *os.Process
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// ssh 和 host 由 sshSource 查找、校验。调用方在来源读取结束时负责 Close。
func openSSHControl(ctx context.Context, ssh, host string, handoff SSHHandoff) (*sshControl, error) {
	if handoff == nil {
		return nil, errors.New("SSH authentication requires an interactive terminal")
	}
	var control *sshControl
	err := handoff(ctx, func() error {
		if err := ctx.Err(); err != nil {
			return err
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
		if err := c.connect(ctx, ssh, host); err != nil {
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

func (c *sshControl) connect(ctx context.Context, ssh, host string) error {
	// 保留前台进程组，OpenSSH 自行从 /dev/tty 认证。标准流不接入应用。
	cmd := exec.Command(ssh, "-M", "-N", "-T", "-S", c.dir+"/m",
		"-oControlPersist=no", "-oForkAfterAuthentication=no", "-oBatchMode=no",
		"-oStrictHostKeyChecking=yes", "-oUpdateHostKeys=no", "-oVerifyHostKeyDNS=no",
		"-oClearAllForwardings=yes", "-oPermitLocalCommand=no", "-oAddKeysToAgent=no",
		"-oConnectTimeout=10", "--", host)
	cmd.Env = sshEnvironment()
	if err := cmd.Start(); err != nil {
		return errors.New("cannot start SSH control connection")
	}
	c.process = cmd.Process
	go func() {
		// 主进程正常关闭也可能返回 255；就绪由控制协议判定。
		_ = cmd.Wait()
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
			// 同一前台进程组的 Ctrl-C 可能先于终端的取消通知到达子进程。
			if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signal() == syscall.SIGINT {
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

// 复用时不再加载用户配置。仅指定 -S 和 BatchMode 仍可能在断线后免密直连。
func (c *sshControl) readOptions() []string {
	return []string{"-F", os.DevNull, "-S", c.dir + "/m", "-oBatchMode=yes", "-oProxyCommand=/usr/bin/false"}
}

func (c *sshControl) Close() error {
	c.closeOnce.Do(func() {
		if c.process != nil {
			// 先让 OpenSSH 恢复回显并退出，只向本次启动的进程发信号。
			_ = c.process.Signal(syscall.SIGTERM)
			select {
			case <-c.done:
			case <-time.After(time.Second):
				_ = c.process.Kill()
				select {
				case <-c.done:
				case <-time.After(time.Second):
					c.closeErr = errors.New("SSH control process did not exit")
					return
				}
			}
		}
		if err := os.RemoveAll(c.dir); err != nil {
			c.closeErr = errors.New("cannot remove private SSH control directory")
		}
	})
	return c.closeErr
}
