package importconfig

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 只模拟进程和控制协议，不读取系统 SSH 配置。第一次 check 故意失败，
// 区分套接字已创建与控制连接已就绪。
func controlFixture(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", ".")
	t.Setenv("SSH_ASKPASS_REQUIRE", "force")
	t.Setenv("SSH_ASKPASS", "/synthetic/askpass")
	const script = `#!/bin/sh
set -eu
case "$1" in
  -M)
    [ "$SSH_ASKPASS_REQUIRE" = never ] && [ -z "$SSH_ASKPASS" ] || exit 2
    printf '%s\n' "$@" > args
    echo $$ > pid
    case "$2" in -N) ;; *) exit 3;; esac
    case "$4" in -S) ;; *) exit 4;; esac
    case "${MODE:-}" in
      reject) echo synthetic-secret >&2; exit 255;;
      interrupt) kill -INT $$; exit 255;;
      stubborn) trap '' TERM; : > waiting; exec /bin/sleep 30;;
      proxy)
        (trap '' TERM INT; : > proxy.ready; exec /bin/sleep 30) > proxy.pipe &
        echo $! > proxy.pid;;
    esac
    : > "$5"
    exec /bin/sleep 30;;
  -F)
    [ "$2" = /dev/null ] && [ "$3" = -S ] && [ -e "$4" ] || exit 255
    [ "$5" = -oBatchMode=yes ] && [ "$6" = -oProxyCommand=/usr/bin/false ] || exit 5
    [ "$7" = -O ] && [ "$8" = check ] || exit 6
    if [ "${MODE:-}" = proxy ] && [ ! -e proxy.ready ]; then exit 1; fi
    if [ ! -e "$4.checked" ]; then : > "$4.checked"; exit 1; fi
    if [ "${MODE:-}" = blocked ]; then exec /bin/sleep 30; fi;;
  *) exit 7;;
esac
`
	if err := os.WriteFile("ssh", []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return "./ssh"
}

// 假进程也独占进程组，但测试不交接运行 go test 的真实终端。
func foregroundSSH(_ context.Context, connect func(int) error) error { return connect(-1) }

func checkControlCleanup(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "kn-") {
			t.Errorf("残留目录 %s", e.Name())
		}
	}
	b, err := os.ReadFile("pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		t.Fatal("无效子进程 ID")
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("主进程未回收: %v", err)
	}
}

func TestSSHControlLifecycle(t *testing.T) {
	ssh := controlFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	open := func() *sshControl {
		c, err := openSSHControl(ctx, ssh, "fixture", foregroundSSH)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		})
		return c
	}
	peer, c := open(), open()
	if peer.dir == c.dir {
		t.Fatal("两次建连共用了控制路径")
	}
	info, err := os.Stat(c.dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("控制目录权限错误")
	}
	args, err := os.ReadFile("args")
	if err != nil {
		t.Fatal(err)
	}
	options := strings.Fields(string(args))
	ignore := slices.Index(options, "-oIgnoreUnknown=ForkAfterAuthentication")
	if ignore < 0 || ignore >= slices.Index(options, "-oForkAfterAuthentication=no") {
		t.Error("旧版客户端必须在解析前只忽略不支持的 ForkAfterAuthentication")
	}
	if strings.Count(string(args), "IgnoreUnknown") != 1 {
		t.Error("不得放宽其他未知配置项")
	}
	if slices.Contains(options, "-G") || slices.Contains(options, "-F") {
		t.Fatal("认证应使用原生 SSH 配置")
	}
	for _, key := range []string{"StrictHostKeyChecking", "UpdateHostKeys", "VerifyHostKeyDNS", "CheckHostIP", "KnownHostsFile", "BatchMode", "ProxyJump", "ProxyCommand"} {
		if strings.Contains(string(args), key) {
			t.Errorf("不应覆盖 OpenSSH 原生配置: %s", key)
		}
	}
	for _, option := range []string{"-T", "-oControlPersist=no", "-oForkAfterAuthentication=no", "-oClearAllForwardings=yes", "-oPermitLocalCommand=no", "-oAddKeysToAgent=no", "--", "fixture"} {
		if !slices.Contains(options, option) {
			t.Errorf("缺少参数 %s", option)
		}
	}
	check := func(conn *sshControl) error {
		return exec.CommandContext(ctx, ssh, append(conn.readOptions(), "-O", "check", "--", "fixture")...).Run()
	}
	if err := check(c); err != nil {
		t.Fatal("就绪检查尚未通过")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := check(c); err == nil {
		t.Fatal("断开后仍然成功")
	}
	if err := check(peer); err != nil {
		t.Fatal("影响了独立连接")
	}
	if err := peer.Close(); err != nil {
		t.Fatal(err)
	}
	checkControlCleanup(t)
}

func TestSSHControlStopsProxyGroup(t *testing.T) {
	ssh := controlFixture(t)
	t.Setenv("MODE", "proxy")
	// 仅代理持有写端，读到 EOF 即可证明其已退出，不依赖系统何时回收孤儿进程。
	if err := syscall.Mkfifo("proxy.pipe", 0600); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Open("proxy.pipe", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, err := openSSHControl(ctx, ssh, "fixture", foregroundSSH)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	data, err := os.ReadFile("proxy.pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 {
		t.Fatal("无效代理 PID")
	}
	group, err := syscall.Getpgid(pid)
	if err != nil || group != c.process.Pid || group == syscall.Getpgrp() {
		t.Fatal("代理未进入独立 SSH 进程组")
	}
	var b [1]byte
	if _, err := syscall.Read(fd, b[:]); err != syscall.EAGAIN {
		t.Fatal("代理未持有写端")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for {
		n, err := syscall.Read(fd, b[:])
		if n == 0 && err == nil {
			break
		}
		if err != syscall.EAGAIN || ctx.Err() != nil {
			t.Fatal("SSH 退出后同组代理仍持有写端")
		}
		time.Sleep(10 * time.Millisecond)
	}
	checkControlCleanup(t)
}

func TestSSHControlHandoff(t *testing.T) {
	ssh := controlFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, handoff := range []SSHHandoff{nil, func(context.Context, func(int) error) error { return context.Canceled }} {
		if c, err := openSSHControl(ctx, ssh, "fixture", handoff); err == nil || c != nil {
			t.Fatal("未交接就启动认证")
		}
	}
	if _, err := os.Stat("pid"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("启动了主进程")
	}
	restore := errors.New("restore failed")
	c, err := openSSHControl(ctx, ssh, "fixture", func(_ context.Context, connect func(int) error) error {
		if err := connect(-1); err != nil {
			return err
		}
		return restore
	})
	if c != nil || !errors.Is(err, restore) {
		t.Fatalf("恢复失败未传回: %v", err)
	}
	checkControlCleanup(t)
}

func TestSSHControlFailure(t *testing.T) {
	for _, mode := range []string{"reject", "interrupt", "blocked", "stubborn"} {
		t.Run(mode, func(t *testing.T) {
			ssh := controlFixture(t)
			t.Setenv("MODE", mode)
			limit := 3 * time.Second
			if mode == "blocked" {
				limit = 500 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			c, err := openSSHControl(ctx, ssh, "fixture", func(_ context.Context, connect func(int) error) error {
				if mode == "stubborn" {
					go func() {
						for ctx.Err() == nil {
							if _, err := os.Stat("waiting"); err == nil {
								cancel()
								return
							}
							time.Sleep(5 * time.Millisecond)
						}
					}()
				}
				err := connect(-1)
				checkControlCleanup(t)
				return err
			})
			if err == nil || c != nil || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("失败后返回连接或泄露下游错误")
			}
			if mode == "blocked" && !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("期望超时: %v", err)
			}
			if (mode == "stubborn" || mode == "interrupt") && !errors.Is(err, context.Canceled) {
				t.Errorf("期望取消: %v", err)
			}
		})
	}
}
