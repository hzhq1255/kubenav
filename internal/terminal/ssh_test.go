package terminal

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestSSHBatchParentTermination(t *testing.T) {
	if os.Getenv("KN_TEST_BATCH_PARENT") == "1" {
		os.Exit(Execute([]string{"import", "--ssh", "fixture", "--remote-path", "/config"}, os.Stdin, os.Stdout, os.Stderr))
	}
	env := isolate(t)
	ssh := filepath.Join(env.home, "bin", "ssh")
	put(t, ssh, `#!/bin/sh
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
	cmd.Env = []string{"KN_TEST_BATCH_PARENT=1", "HOME=" + env.home, "PATH=" + filepath.Dir(ssh), "KUBENAV_HOME=" + env.root}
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
		data, err := os.ReadFile(filepath.Join(env.home, "ssh.pid"))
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
	if len(entries(t, env.store)) != 0 {
		t.Fatal("终止读取后写入了库")
	}
}

// 只接受本次主进程创建的路径。所有读取缺少复用参数或改用直连都会失败。
func sshSourceFixture(t *testing.T) (sandbox, importing.Importer, importing.ImportSource) {
	t.Helper()
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("TMPDIR", ".")
	t.Setenv("PATH", env.home+"/bin")
	put(t, "bin/ssh", `#!/bin/sh
set -eu
[ "$SSH_ASKPASS_REQUIRE" = never ] && [ -z "$SSH_ASKPASS" ] || exit 9
case "$1" in
  -oForkAfterAuthentication=no) [ "$#" = 2 ] && [ "$2" = -V ] || exit 8; exit 0;;
  -M) echo master >> events; echo $$ > master.pid; echo "$5" > path; : > "$5"; exec /bin/sleep 30;;
  -F) [ "$2" = /dev/null ] && [ "$3" = -S ] && [ "$4" = "$(/bin/cat path)" ] && [ -e "$4" ] || exit 10;;
  *) echo fallback >> events; exit 11;;
esac
[ "$5" = -oBatchMode=yes ] && [ "$6" = -oProxyCommand=/usr/bin/false ] || exit 12
if [ "$7" = -O ]; then [ "$8" = check ]; exit; fi
[ "$7" = -T ] && [ "$8" = -- ] && [ "$9" = fixture ] || exit 13
case "${10}" in
  "cd -P './link/../' && pwd -P") echo bind >> events; echo /fixed;;
  "cat < '/fixed/config'") echo config >> events; /bin/cat config;;
  "cat < '/fixed/client.crt'") echo cert >> events; /bin/cat cert;;
  "cat < '/fixed/client.key'") echo key >> events; /bin/cat key;;
  *) exit 14;;
esac
`)
	if err := os.Chmod("bin/ssh", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "config", strings.Replace(config("https://fixture.invalid", "unused"), `token: "unused"`, "client-certificate: client.crt, client-key: client.key", 1)+"- name: second\n  context: {cluster: cluster, user: operator}\n")
	put(t, "cert", "fixture-cert")
	put(t, "key", "fixture-key")
	importer := newApp(env.home, env.store).importer.WithSSHHandoff(func(_ context.Context, connect func(int) error) error {
		return connect(-1)
	})
	return env, importer, importing.ImportSource{Kind: importing.SSHHost, Locator: "fixture", Path: "link/../config"}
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
	put(t, "events", "")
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
	old := entries(t, env.store)[0]
	before, err := os.ReadFile(env.store.Path(old.ID))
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
	after, err := os.ReadFile(env.store.Path(old.ID))
	if err != nil || string(before) != string(after) || entries(t, env.store)[0].Digest != old.Digest {
		t.Fatal("失败刷新修改了配置或摘要")
	}
	put(t, "key", "rotated")
	plan, problems, err = importer.PlanRefresh(ctx, old.ID)
	if err != nil || len(problems) != 0 || !plan.HasChanges() {
		t.Fatal("刷新失败", err)
	}
	checkSSHReads(t, reads)
	if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatal("刷新写入失败", err)
	}
	got := entries(t, env.store)[0]
	if got.ID != old.ID || got.Name != old.Name || got.Source != old.Source || got.Digest == old.Digest {
		t.Fatal("刷新未保留来源及管理信息或未更新摘要")
	}
}

func TestSSHSelectionAndOpenFailureReleaseControl(t *testing.T) {
	env, importer, source := sshSourceFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	selection := interaction.ImportSelection{Choose: func(string, []importing.SourceContext) ([]string, error) { return nil, interaction.ErrCancelled }}
	if _, _, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatal("选择取消未传回", err)
	}
	checkSSHReads(t, "master bind config")
	selection = interaction.ImportSelection{Names: []string{"missing"}}
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("不存在的 context 未拒绝")
	}
	checkSSHReads(t, "master bind config")
	put(t, "config", "invalid")
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("主文件解析失败未传回")
	}
	checkSSHReads(t, "master bind config")
	if len(entries(t, env.store)) != 0 {
		t.Fatal("取消或失败后写入了库")
	}
}

func TestTUISSHCancelDuringContextSelection(t *testing.T) {
	env, importer, _ := sshSourceFixture(t)
	a := testApp(env, locale.English)
	a.importer = importer
	d, quit := startTestUI(t, a)
	d.expect("The library is empty")
	d.typeText("a")
	d.expect("Import source", "SSH host")
	d.press(tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	d.expect("SSH alias")
	d.typeText("fixture")
	d.press(tcell.KeyEnter)
	d.expect("Remote kubeconfig path")
	d.typeText("link/../config")
	d.press(tcell.KeyEnter)
	d.expect("Select contexts", "shared", "second")
	// 模拟读取上下文从外部取消，不给弹窗发送 Esc 或 Enter。
	d.ui.screen.QueueUpdate(func() { d.ui.cancelBusy() })
	for deadline := time.Now().Add(2 * time.Second); ; {
		text, _ := d.snapshot()
		if strings.Contains(text, "Cancelled.") {
			break
		}
		if time.Now().After(deadline) {
			d.press(tcell.KeyEscape)
			d.expect("Cancelled.")
			t.Fatal("取消后仍在等待 context 选择按键")
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.expect("Cancelled.", "The library is empty")
	d.forbid("Select contexts", "Write the previewed changes?")
	checkSSHReads(t, "master bind config")
	data, err := os.ReadFile("master.pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		t.Fatal("取消选择后 SSH 控制进程未回收")
	}
	if len(entries(t, env.store)) != 0 {
		t.Fatal("取消选择后写入了库")
	}
	// 确认工作协程已退出，事件循环可以执行下一次操作。
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	quit()
}

type sshTestScreen struct {
	tcell.Screen
	events []string
	fail   string
}

func (s *sshTestScreen) Suspend() error {
	s.events = append(s.events, "suspend")
	if s.fail == "suspend" {
		return errors.New("suspend")
	}
	return nil
}

func (s *sshTestScreen) Resume() error {
	s.events = append(s.events, "resume")
	if s.fail == "resume" {
		return errors.New("resume")
	}
	return nil
}

func TestTUISSHScreenHandoff(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
		fatal      bool
	}{
		{"ok", "suspend restore connect restore resume", false},
		{"no-state", "", false},
		{"suspend", "suspend", false},
		{"before", "suspend restore", true},
		{"connect", "suspend restore connect restore resume", false},
		{"after", "suspend restore connect restore", true},
		{"resume", "suspend restore connect restore resume", true},
	} {
		mode := tc.mode
		t.Run(mode, func(t *testing.T) {
			u, err := newTerminalUI(testApp(isolate(t), locale.English).tuiBackend())
			if err != nil {
				t.Fatal(err)
			}
			s := &sshTestScreen{Screen: tcell.NewSimulationScreen("UTF-8"), fail: mode}
			if mode != "no-state" {
				calls := 0
				u.restoreTerminal = func() error {
					s.events = append(s.events, "restore")
					calls++
					if (mode == "before" && calls == 1) || (mode == "after" && calls == 2) {
						return errors.New("restore")
					}
					return nil
				}
			}
			u.screen.SetScreen(s)
			done := make(chan error, 1)
			go func() { done <- u.screen.Run() }()
			defer func() {
				u.screen.Stop()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			err = u.authenticateSSH(t.Context(), func(int) error {
				s.events = append(s.events, "connect")
				if mode == "connect" {
					return context.Canceled
				}
				return nil
			})
			if strings.Join(s.events, " ") != tc.want || (err == nil) != (mode == "ok") || (u.terminalErr != nil) != tc.fatal {
				t.Fatalf("终端交接顺序或返回值异常: %v %v", s.events, err)
			}
		})
	}
}

func TestTUISSHRestoreFailureStopsAfterCleanup(t *testing.T) {
	env, _, source := sshSourceFixture(t)
	u, err := newTerminalUI(testApp(env, locale.English).tuiBackend())
	if err != nil {
		t.Fatal(err)
	}
	u.screen.SetScreen(tcell.NewSimulationScreen("UTF-8"))
	u.restoreTerminal = func() error { return errors.New("restore") }
	finished := make(chan error, 1)
	go func() { finished <- u.screen.Run() }()
	u.screen.QueueUpdate(func() {
		u.runTask("Import", func() (tuiOutcome, error) {
			reader := u.backend.importer.WithSSHHandoff(u.authenticateSSH)
			_, _, err := interaction.CollectImport(t.Context(), reader, source, model.Metadata{}, interaction.ImportSelection{All: true})
			return tuiOutcome{}, err
		})
	})
	select {
	case err := <-finished:
		if err != nil || u.terminalErr == nil {
			t.Fatalf("恢复失败未终止界面: %v", err)
		}
	case <-time.After(3 * time.Second):
		u.screen.Stop()
		t.Fatal("恢复失败后仍在等待全屏事件")
	}
	if _, err := os.Stat("events"); !os.IsNotExist(err) || len(entries(t, env.store)) != 0 {
		t.Fatal("恢复失败后仍启动了 SSH 或写入库")
	}
}

func TestSSHChoiceCancellation(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if canAuthenticateSSH(in, out) {
		t.Fatal("管道允许交互")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := sshChoiceReader{ctx, bufio.NewReader(in), int(in.Fd())}
	if _, err := out.WriteString("1\ny\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || line != "1\n" {
		t.Fatal("选择输入读取失败")
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if line, err := reader.in.ReadString('\n'); err != nil || line != "y\n" {
		t.Fatal("写入确认内容发生变化")
	}
	cancel()
	if _, err := reader.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatal("取消未中止编号选择")
	}
}
