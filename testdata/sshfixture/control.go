// Package sshfixture 为 CLI 和全屏测试提供独立的模拟 SSH 控制进程。
package sshfixture

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// InstallControl 复用已构建的测试程序，避免并发首次执行临时脚本耗尽 SSH 探测时限。
func InstallControl(t *testing.T, home string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(bin, "ssh")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	t.Setenv("TMPDIR", ".")
	t.Setenv("PATH", bin)
	t.Setenv("KN_TEST_SSH_CONTROL", "1")
	// 仅取消辅助进程退出前的额外等待，保留竞态检测和其余选项。
	t.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
}

// RunControl 由 TestMain 调用。只接受本次主进程的控制路径，不允许回退到直连。
func RunControl() {
	if filepath.Base(os.Args[0]) == "ssh" && os.Getenv("KN_TEST_SSH_CONTROL") == "1" {
		os.Exit(control(os.Args[1:]))
	}
}

func event(name string) {
	f, err := os.OpenFile("events", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		os.Exit(1)
	}
	_, err = fmt.Fprintln(f, name)
	if f.Close() != nil || err != nil {
		os.Exit(1)
	}
}

func control(args []string) int {
	if os.Getenv("SSH_ASKPASS_REQUIRE") != "never" || os.Getenv("SSH_ASKPASS") != "" {
		return 9
	}
	if slices.Equal(args, []string{"-oForkAfterAuthentication=no", "-V"}) {
		return 0
	}
	// 控制路径来自子进程参数。所有标记都限制在测试工作目录内。
	root, err := os.OpenRoot(".")
	if err != nil {
		return 1
	}
	defer root.Close()
	if len(args) >= 5 && args[0] == "-M" && args[3] == "-S" {
		dir := filepath.Dir(args[4])
		if !strings.HasPrefix(dir, "kn-") || filepath.Base(dir) != dir ||
			(args[4] != "./"+dir+"/m" && args[4] != dir+"/m") {
			return 10
		}
		if info, err := root.Lstat(dir); err != nil || !info.IsDir() {
			return 10
		}
		event("master")
		fmt.Fprintln(os.Stderr, "fixture-auth-private")
		if root.WriteFile("master.pid", []byte(strconv.Itoa(os.Getpid())), 0600) != nil ||
			root.WriteFile("path", []byte(args[4]), 0600) != nil {
			return 1
		}
		marker, err := root.OpenFile(args[4], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil || marker.Close() != nil {
			return 1
		}
		time.Sleep(30 * time.Second)
		return 0
	}
	path, err := root.ReadFile("path")
	if err != nil || len(args) != 10 || !slices.Equal(args[:6], []string{
		"-F", os.DevNull, "-S", string(path), "-oBatchMode=yes", "-oProxyCommand=/usr/bin/false",
	}) {
		event("fallback")
		return 10
	}
	if info, err := root.Lstat(string(path)); err != nil || !info.Mode().IsRegular() {
		return 10
	}
	if slices.Equal(args[6:], []string{"-O", "check", "--", "fixture"}) {
		return 0
	}
	if !slices.Equal(args[6:9], []string{"-T", "--", "fixture"}) {
		return 13
	}
	var name string
	switch args[9] {
	case "cd -P './link/../' && pwd -P":
		event("bind")
		fmt.Println("/fixed")
		return 0
	case "cat < '/fixed/config'":
		name = "config"
	case "cat < '/fixed/client.crt'":
		name = "cert"
	case "cat < '/fixed/client.key'":
		name = "key"
	default:
		return 14
	}
	event(name)
	fmt.Fprintln(os.Stderr, "fixture-read-private")
	data, err := os.ReadFile(name)
	if err != nil {
		return 1
	}
	if _, err := os.Stdout.Write(data); err != nil {
		return 1
	}
	return 0
}
