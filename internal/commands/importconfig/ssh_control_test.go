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
  fixture-ready) exit 0;;
  -oForkAfterAuthentication=no)
    [ "$#" = 2 ] && [ "$2" = -V ] || exit 8
    case "${MODE:-}" in
      old) exit 255;;
      probe-error) echo synthetic-secret >&2; exit 1;;
      probe-hang) echo $$ > probe.pid; exec /bin/sleep 30;;
    esac;;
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
    if [ "${MODE:-}" = blocked ]; then : > checking; exec /bin/sleep 30; fi;;
  *) exit 7;;
esac
`
	if err := os.WriteFile("ssh", []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	// macOS 首次执行新写入的脚本可能耗时数秒。把夹具启动放在业务计时之外，
	// 仍由被测代码实际执行 -V 探测，保留探测及控制检查各自的超时。
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "./ssh", "fixture-ready").Run(); err != nil {
		t.Fatalf("启动 SSH 测试脚本: %v", err)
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
	if slices.Contains(options, "-G") || slices.Contains(options, "-F") {
		t.Fatal("认证应使用原生 SSH 配置")
	}
	for _, key := range []string{"IgnoreUnknown", "StrictHostKeyChecking", "UpdateHostKeys", "VerifyHostKeyDNS", "CheckHostIP", "KnownHostsFile", "BatchMode", "ProxyJump", "ProxyCommand"} {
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

func TestSSHControlUserIgnoreUnknown(t *testing.T) {
	client, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("未安装 OpenSSH")
	}
	ssh := controlFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	supported, err := supportsSSHNoFork(ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	if !supported {
		t.Setenv("MODE", "old")
	}
	c, err := openSSHControl(ctx, ssh, "fixture.invalid", foregroundSSH)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	args, err := os.ReadFile("args")
	if err != nil {
		t.Fatal(err)
	}
	// 仅在测试中用 -G 解析合成配置，复用实际生成的主进程参数，不发起连接。
	check := exec.CommandContext(ctx, client, append([]string{"-G", "-F", "/dev/stdin"}, strings.Fields(string(args))...)...)
	check.Stdin = strings.NewReader("IgnoreUnknown FixtureOnlyOption\nFixtureOnlyOption yes\n")
	if err := check.Run(); err != nil {
		t.Fatalf("用户 IgnoreUnknown 被覆盖: %v", err)
	}
}

func TestSSHControlLegacyForkOption(t *testing.T) {
	ssh := controlFixture(t)
	t.Setenv("MODE", "old")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, err := openSSHControl(ctx, ssh, "fixture", foregroundSSH)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile("args")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(args), "ForkAfterAuthentication") || strings.Contains(string(args), "IgnoreUnknown") || !strings.Contains(string(args), "-oControlPersist=no") {
		t.Fatal("旧版主进程收到不支持的参数、覆盖了用户忽略名单或启用了持久连接")
	}
	checkControlCleanup(t)
}

func TestSSHControlProbeFailure(t *testing.T) {
	for _, mode := range []string{"missing", "probe-error", "probe-hang"} {
		t.Run(mode, func(t *testing.T) {
			ssh := controlFixture(t)
			t.Setenv("MODE", mode)
			if mode == "missing" {
				ssh = "./missing"
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			c, err := openSSHControl(ctx, ssh, "fixture", foregroundSSH)
			if c != nil {
				_ = c.Close()
				t.Fatal("探测失败后仍启动了主进程")
			}
			if err == nil || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("探测失败未返回脱敏错误")
			}
			if _, err := os.Stat("pid"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("探测失败仍尝试建连")
			}
			if mode == "probe-hang" {
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal("探测未按期超时", err)
				}
				data, err := os.ReadFile("probe.pid")
				if err != nil {
					t.Fatal(err)
				}
				pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
				if err != nil || pid <= 1 || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
					t.Fatal("阻塞探测进程未回收")
				}
			}
		})
	}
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
	// 只终止组长，代理忽略 TERM。直接检查 done 边界，不能靠 Close 补救。
	if err := c.process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
	case <-ctx.Done():
		t.Fatal("组长退出后未完成清理")
	}
	if n, err := syscall.Read(fd, b[:]); n != 0 || err != nil {
		t.Fatal("组长退出并通知完成时同组代理仍持有写端", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := syscall.Read(fd, b[:]); n != 0 || err != nil {
		t.Fatal("关闭返回时未读到 EOF", err)
	}
	checkControlCleanup(t)
}

func TestSSHProcGroupEmpty(t *testing.T) {
	// 仅使用合成目录；非本组的 stat 故意不可解析。
	root := t.TempDir()
	for _, name := range []string{"self", "41", "42", "43", "44"} {
		if err := os.Mkdir(root+"/"+name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(root+"/41/stat", []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	getpgid := func(pid int) (int, error) {
		switch pid {
		case 41:
			return 41, nil
		case 42, 43:
			return 0, syscall.ESRCH
		case 44:
			return 40, nil
		default:
			t.Fatal("查询了非数字目录")
		}
		return 0, nil
	}
	writeStat := func(state, threads string) {
		t.Helper()
		// 第 3 项 state，第 4–19 项 ppid 至 nice，第 20 项 num_threads，随后为 itrealvalue、starttime。
		stat := "44 (a) b) " + state + " 1 40 40 0 -1 4194304 10 0 0 0 4 2 0 0 20 0"
		if threads != "" {
			stat += " " + threads + " 0 12345"
		}
		if err := os.WriteFile(root+"/44/stat", []byte(stat+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		state, threads string
		empty, fail    bool
	}{
		{"Z", "1", true, false}, {"X", "1", true, false},
		{"Z", "2", false, false}, {"X", "12", false, false},
		{"S", "1", false, false}, {"D", "1", false, false},
		{"", "1", false, true}, {"Z", "", false, true},
		{"Z", "0", false, true}, {"X", "-1", false, true}, {"Z", "1x", false, true},
	} {
		writeStat(tc.state, tc.threads)
		empty, err := sshProcGroupEmpty(root, 40, getpgid, time.Now().Add(time.Second))
		if empty != tc.empty || (err != nil) != tc.fail {
			t.Errorf("状态 %q，线程数 %q: empty=%v err=%v", tc.state, tc.threads, empty, err)
		}
	}
	writeStat("Z", "1")
	for _, queryErr := range []error{nil, syscall.EPERM} {
		lookup := func(pid int) (int, error) {
			if pid == 43 {
				return 40, queryErr
			}
			return getpgid(pid)
		}
		empty, err := sshProcGroupEmpty(root, 40, lookup, time.Now().Add(time.Second))
		if empty || !errors.Is(err, queryErr) {
			t.Errorf("成员 stat 缺失或组查询失败时误判: empty=%v err=%v", empty, err)
		}
	}
	if _, err := sshProcGroupEmpty(root, 40, getpgid, time.Now()); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("未遵守检查期限")
	}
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

func TestSSHControlEscalatesBeforeWait(t *testing.T) {
	// 故意把 Wait 延迟到交还边界之后。主进程和代理均忽略 TERM，只有代理保留写端。
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd := exec.Command("/bin/sh", "-c", `trap '' TERM; (printf x; exec /bin/sleep 30) & exec /bin/sleep 30 >/dev/null`)
	cmd.Env = []string{"HOME=" + t.TempDir()}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if n, err := r.Read(b[:]); n != 1 || err != nil {
		t.Fatal("代理未启动", err)
	}
	fd := int(r.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	c := sshControl{dir: t.TempDir(), process: cmd.Process, done: make(chan struct{})}
	if err := c.Close(); err == nil {
		t.Fatal("未回收主进程时不能报告关闭成功")
	}
	// 与认证交接回调返回时相同，立即检查 EOF，不等待 Wait 或额外轮询。
	if n, err := syscall.Read(fd, b[:]); n != 0 || err != nil {
		t.Fatal("超时交还时同组代理仍持有写端", err)
	}
}

func TestSSHControlFailure(t *testing.T) {
	for _, mode := range []string{"reject", "interrupt", "blocked", "stubborn"} {
		t.Run(mode, func(t *testing.T) {
			ssh := controlFixture(t)
			t.Setenv("MODE", mode)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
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
			if mode == "blocked" {
				if _, e := os.Stat("checking"); e != nil || !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("控制就绪检查未按期超时: %v, %v", e, err)
				}
			}
			if (mode == "stubborn" || mode == "interrupt") && !errors.Is(err, context.Canceled) {
				t.Errorf("期望取消: %v", err)
			}
		})
	}
}
