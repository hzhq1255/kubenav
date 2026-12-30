package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestTUISSHCancelDuringContextSelection(t *testing.T) {
	env, importer, _ := sshSourceFixture(t)
	a := testApp(env, i18n.English)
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
	d.forbid("fixture-auth-private", "fixture-read-private", "client-key: client.key")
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
	d.forbid("Select contexts", "Write the previewed changes?", "fixture-auth-private", "fixture-read-private", "client-key: client.key")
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
			u, err := newTerminalUI(testApp(isolate(t), i18n.English).tuiBackend())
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
	u, err := newTerminalUI(testApp(env, i18n.English).tuiBackend())
	if err != nil {
		t.Fatal(err)
	}
	u.screen.SetScreen(tcell.NewSimulationScreen("UTF-8"))
	u.restoreTerminal = func() error { return errors.New("restore") }
	finished := make(chan error, 1)
	go func() { finished <- u.screen.Run() }()
	u.screen.QueueUpdate(func() {
		u.runTask("Import", func() (tuiOutcome, error) {
			reader := u.backend.Importer.WithSSHHandoff(u.authenticateSSH)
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

func TestTUISSHImportCancellationStopsRead(t *testing.T) {
	env := isolate(t)
	source := filepath.Join(env.home, "input.yaml")
	put(t, source, strings.Replace(config("https://other.example.invalid", "test-remote"),
		`token: "test-remote"`, `tokenFile: token.txt`, 1))
	bin := filepath.Join(env.home, "bin")
	ssh := filepath.Join(bin, "ssh")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, ssh); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(env.home, "ssh-started")
	t.Setenv("PATH", bin)
	t.Setenv("KN_TEST_SSH_SOURCE", source)
	t.Setenv("KN_TEST_SSH_STARTED", started)

	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("The library is empty")
	d.typeText("a")
	d.expect("Import source", "SSH host")
	d.press(tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	d.expect("SSH alias")
	d.typeText("mock-ssh")
	d.press(tcell.KeyEnter)
	d.expect("Remote kubeconfig path")
	d.press(tcell.KeyEnter)
	d.expect("Esc Cancel operation")
	for deadline := time.Now().Add(3 * time.Second); ; {
		if _, err := os.Stat(started); err == nil {
			break
		} else if !os.IsNotExist(err) || time.Now().After(deadline) {
			t.Fatalf("SSH did not start reading the reference: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.", "The library is empty")
	quit()
	if got := entries(t, env.store); len(got) != 0 {
		t.Fatal("cancelled SSH import wrote to the library")
	}
}

type handoffRecorder struct {
	importing.Importer
	handoff importing.SSHHandoff
}

func (r handoffRecorder) WithSSHHandoff(handoff importing.SSHHandoff) importing.Importer {
	r.handoff = handoff
	return r
}

func TestTUIRechecksSSHForegroundForEachRead(t *testing.T) {
	checks, foreground := 0, false
	u := terminalUI{backend: Backend{
		Importer: handoffRecorder{},
		CanAuthenticateSSH: func() bool {
			checks++
			return foreground
		},
	}}
	for _, step := range []struct {
		kind                importing.SourceKind
		foreground, handoff bool
		checks              int
	}{
		{importing.LocalFile, true, false, 0},
		{importing.SSHHost, false, false, 1},
		{importing.SSHHost, true, true, 2},
		{importing.SSHHost, false, false, 3},
		{importing.LocalFile, true, false, 3},
	} {
		foreground = step.foreground
		reads := 0
		err := u.readSource(t.Context(), step.kind, func(_ context.Context, reader importing.Importer) error {
			reads++
			if got := reader.(handoffRecorder).handoff != nil; got != step.handoff {
				t.Fatalf("%s 前台=%t，认证交接=%t", step.kind, foreground, got)
			}
			return nil
		})
		if err != nil || reads != 1 || checks != step.checks {
			t.Fatalf("%s 前台=%t，读取 %d 次，累计检查 %d 次，预期 %d 次，错误 %v", step.kind, foreground, reads, checks, step.checks, err)
		}
	}
}
