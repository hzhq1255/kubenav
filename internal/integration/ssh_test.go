package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
	"github.com/hzhq1255/kubenav/testdata/sshfixture"
)

func TestSSHBatchParentTermination(t *testing.T) {
	if os.Getenv("KN_TEST_BATCH_PARENT") == "1" {
		os.Exit(commands.Execute([]string{"import", "--ssh", "fixture", "--remote-path", "/config"}, os.Stdin, os.Stdout, os.Stderr))
	}
	env := commandtest.Isolate(t)
	ssh := filepath.Join(env.Home, "bin", "ssh")
	clitest.Put(t, ssh, `#!/bin/sh
set -eu
[ "$3" = BatchMode=yes ] || exit 10
echo $$ > "$HOME/ssh.pid"
exec /bin/sleep 30
`)
	if err := os.Chmod(ssh, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSSHBatchParentTermination$")
	cmd.Env = []string{"KN_TEST_BATCH_PARENT=1", "HOME=" + env.Home, "PATH=" + filepath.Dir(ssh), "KUBENAV_HOME=" + env.Root}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	var pid int
	for pid == 0 {
		if ctx.Err() != nil {
			t.Fatal("非交互 SSH 未启动")
		}
		data, err := os.ReadFile(filepath.Join(env.Home, "ssh.pid"))
		if err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if pid == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if pid <= 1 {
		t.Fatal("模拟 SSH 的 PID 无效")
	}
	defer func() {
		if group, err := syscall.Getpgid(pid); err == nil && group == pid {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}()
	// 只通知 CLI，不向它的进程组或已独立建会话的 SSH 发送信号。
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("CLI 退出后独立 SSH 仍在运行: %v", err)
	}
	if ctx.Err() != nil || cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("期望 CLI 取消退出，得到 %v", cmd.ProcessState)
	}
	if len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("终止读取后写入了库")
	}
}

// 只接受本次主进程创建的路径。所有读取缺少复用参数或改用直连都会失败。
func sshSourceFixture(t *testing.T) (commandtest.Sandbox, importing.Importer, importing.ImportSource) {
	t.Helper()
	env := commandtest.Isolate(t)
	sshfixture.InstallControl(t, env.Home)
	clitest.Put(t, "config", strings.Replace(commandtest.Config("https://fixture.invalid", "unused"), `token: "unused"`, "client-certificate: client.crt, client-key: client.key", 1)+"- name: second\n  context: {cluster: cluster, user: operator}\n")
	clitest.Put(t, "cert", "fixture-cert")
	clitest.Put(t, "key", "fixture-key")
	importer := wiring.Bind(env.Home, env.Store).Importer.WithSSHHandoff(func(_ context.Context, connect func(int) error) error {
		return connect(-1)
	})
	return env, importer, importing.ImportSource{Kind: importing.SSHHost, Locator: "fixture", Path: "link/../config"}
}

func TestSSHFixtureRejectsLinkedControlDirectory(t *testing.T) {
	outside := t.TempDir()
	target := filepath.Join(outside, "m")
	clitest.Put(t, target, "unchanged")
	sshSourceFixture(t)
	if err := os.Symlink(outside, "kn-linked"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSH_ASKPASS_REQUIRE", "never")
	t.Setenv("SSH_ASKPASS", "")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-M", "-N", "-T", "-S", "./kn-linked/m")
	runErr := cmd.Run()
	if data, err := os.ReadFile(target); err != nil || string(data) != "unchanged" {
		t.Fatalf("模拟 SSH 改动了夹具目录外的文件：%v", err)
	}
	var exit *exec.ExitError
	if !errors.As(runErr, &exit) || exit.ExitCode() != 10 {
		t.Fatalf("模拟 SSH 未明确拒绝软链目录：%v", runErr)
	}
}

func TestSSHFixturePreservesExistingControlMarker(t *testing.T) {
	sshSourceFixture(t)
	t.Setenv("SSH_ASKPASS_REQUIRE", "never")
	t.Setenv("SSH_ASKPASS", "")
	const marker = "./kn-existing/m"
	clitest.Put(t, marker, "unchanged")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-M", "-N", "-T", "-S", marker)
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("模拟 SSH 未拒绝已有标记：%v", err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "unchanged" {
		t.Fatalf("模拟 SSH 覆盖了已有标记：%v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../master.pid", marker); err != nil {
		t.Fatal(err)
	}
	check := exec.CommandContext(ctx, "ssh", "-F", os.DevNull, "-S", marker,
		"-oBatchMode=yes", "-oProxyCommand=/usr/bin/false", "-O", "check", "--", "fixture")
	if err := check.Run(); !errors.As(err, &exit) || exit.ExitCode() != 10 {
		t.Fatalf("复用检查未拒绝软链标记：%v", err)
	}
}

func checkSSHReads(t *testing.T, want string) {
	t.Helper()
	events, err := os.ReadFile("events")
	if err != nil || strings.Join(strings.Fields(string(events)), " ") != want {
		t.Fatalf("SSH 读取顺序: %q, %v", events, err)
	}
	if dirs, err := filepath.Glob("kn-*"); err != nil || len(dirs) > 0 {
		t.Fatal("读取结束后控制目录仍存在")
	}
	clitest.Put(t, "events", "")
}

func TestSSHImportAndRefreshShareControl(t *testing.T) {
	env, importer, source := sshSourceFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	const reads = "master bind config cert key"
	draft, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{Name: "keep"}, interaction.ImportSelection{Names: []string{"shared"}})
	if err != nil || len(problems) != 0 {
		t.Fatalf("导入失败: %v %v", err, problems)
	}
	checkSSHReads(t, reads)
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatal("写入失败", err)
	}
	old := commandtest.Entries(t, env.Store)[0]
	before, err := os.ReadFile(env.Store.Path(old.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("key"); err != nil {
		t.Fatal(err)
	}
	plan, problems, err = importer.PlanRefresh(ctx, old.ID)
	if err != nil || len(problems) != 1 || plan.HasChanges() {
		t.Fatal("引用失败仍允许写入")
	}
	checkSSHReads(t, reads)
	after, err := os.ReadFile(env.Store.Path(old.ID))
	if err != nil || string(before) != string(after) || commandtest.Entries(t, env.Store)[0].Digest != old.Digest {
		t.Fatal("失败刷新修改了配置或摘要")
	}
	clitest.Put(t, "key", "rotated")
	plan, problems, err = importer.PlanRefresh(ctx, old.ID)
	if err != nil || len(problems) != 0 || !plan.HasChanges() {
		t.Fatal("刷新失败", err)
	}
	checkSSHReads(t, reads)
	if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatal("刷新写入失败", err)
	}
	got := commandtest.Entries(t, env.Store)[0]
	if got.ID != old.ID || got.Name != old.Name || got.Source != old.Source || got.Digest == old.Digest {
		t.Fatal("刷新未保留来源及管理信息或未更新摘要")
	}
}

func TestSSHSelectionAndOpenFailureReleaseControl(t *testing.T) {
	env, importer, source := sshSourceFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	choices := 0
	selection := interaction.ImportSelection{Choose: func(string, []importing.SourceContext) ([]string, error) {
		choices++
		return nil, interaction.ErrCancelled
	}}
	_, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection)
	if len(problems) != 0 || choices != 1 {
		t.Fatalf("SSH 来源未正常进入选择：选择次数=%d，来源问题=%v，错误=%v", choices, problems, err)
	}
	if !errors.Is(err, interaction.ErrCancelled) {
		t.Fatal("选择取消未传回", err)
	}
	checkSSHReads(t, "master bind config")
	selection = interaction.ImportSelection{Names: []string{"missing"}}
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("不存在的 context 未拒绝")
	}
	checkSSHReads(t, "master bind config")
	clitest.Put(t, "config", "invalid")
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("主文件解析失败未传回")
	}
	checkSSHReads(t, "master bind config")
	if len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("取消或失败后写入了库")
	}
}

func TestSSHContextMenuInputHandoff(t *testing.T) {
	if os.Getenv("KN_TEST_SSH_MENU") == "1" {
		os.Exit(commands.Execute([]string{"import", "--ssh", "fixture", "--remote-path", "/config", "--no-edit"}, os.Stdin, os.Stdout, os.Stderr))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input string
		exit        int
	}{
		{"interrupt", "", 2},
		{"reject", "1\nn\n", 2},
		{"accept", "1\ny\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := commandtest.Isolate(t)
			ssh := filepath.Join(env.Home, "bin", "ssh")
			clitest.Put(t, ssh, `#!/bin/sh
set -eu
[ "$3" = BatchMode=yes ] && [ "$9" = fixture ] && [ "${10}" = "cat < '/config'" ] || exit 10
exec /bin/cat "$HOME/config"
`)
			if err := os.Chmod(ssh, 0700); err != nil {
				t.Fatal(err)
			}
			clitest.Put(t, filepath.Join(env.Home, "config"), commandtest.Config("https://fixture.invalid", "synthetic")+
				"- name: second\n  context: {cluster: cluster, user: operator}\n")
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSSHContextMenuInputHandoff$")
			cmd.Env = []string{"KN_TEST_SSH_MENU=1", "HOME=" + env.Home, "PATH=" + filepath.Dir(ssh), "KUBENAV_HOME=" + env.Root}
			var out bytes.Buffer
			cmd.Stdout = &out
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			diag, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					_ = cmd.Wait()
				}
			}()
			// 等实际菜单输出后再发送信号。保持管道打开，避免 EOF 代替中断。
			reader := bufio.NewReader(diag)
			var menu strings.Builder
			for !strings.HasSuffix(menu.String(), "): ") {
				b, err := reader.ReadByte()
				if err != nil {
					t.Fatalf("未收到上下文提示：%v %q", err, menu.String())
				}
				menu.WriteByte(b)
			}
			if !strings.Contains(menu.String(), "1. second") || !strings.Contains(menu.String(), "2. shared *") || !strings.HasSuffix(menu.String(), "default 2): ") {
				t.Fatalf("缺少多上下文菜单：%q", menu.String())
			}
			if tc.input == "" {
				err = cmd.Process.Signal(os.Interrupt)
			} else {
				_, err = io.WriteString(in, tc.input)
			}
			if err != nil {
				t.Fatal(err)
			}
			rest, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			waitErr := cmd.Wait()
			if ctx.Err() != nil || cmd.ProcessState.ExitCode() != tc.exit || out.Len() != 0 {
				t.Fatalf("exit=%v wait=%v ctx=%v stdout=%q stderr=%q", cmd.ProcessState, waitErr, ctx.Err(), out.String(), rest)
			}
			if bytes.Contains(rest, []byte("Write the previewed changes?")) != (tc.input != "") {
				t.Fatalf("确认提示与选择状态不符：%q", rest)
			}
			if tc.exit == 2 {
				if _, err := os.Stat(env.Root); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("取消后创建了活动库：%v", err)
				}
			} else if rows := commandtest.Entries(t, env.Store); len(rows) != 1 || rows[0].Context != "second" {
				t.Fatal("确认后应只写入所选上下文")
			}
		})
	}
}
