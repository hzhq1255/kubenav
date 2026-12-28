package tui

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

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
