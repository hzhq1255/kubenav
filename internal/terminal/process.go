package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"golang.org/x/sys/unix"
)

func (a app) exact(query string) (string, error) {
	entries, err := a.directory.Entries()
	if err != nil {
		return "", err
	}
	return environment.ExactID(entries, query)
}

// 菜单与子进程共用 stdin，不能让菜单预读选择行之后的内容。
type menuInput struct{ io.Reader }

func (m menuInput) Read(p []byte) (int, error) {
	return m.Reader.Read(p[:min(1, len(p))])
}

func (a app) chooseShellTarget(query, title string) (activation.SwitchTarget, error) {
	a.console.in = bufio.NewReader(menuInput{a.stdin})
	return a.chooseTarget(query, title)
}

type childStatus int

func (s childStatus) Error() string { return fmt.Sprintf("child exited with status %d", s) }

func (a app) interactiveShell(scope string) bool {
	if scope != "session" || !a.terminal {
		return false
	}
	if tty, ok := a.console.out.(interface{ isTTY() bool }); ok {
		return tty.isTTY()
	}
	tty, ok := a.console.out.(*os.File)
	if !ok {
		return false
	}
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}

// 子 shell 可能已接管前台，异常退出也未必归还。已启用 TOSTOP 时跳过提示。
func (a app) writeShellPrompt(render func(view.UI)) {
	u := view.New(a.console.out, a.lang)
	var text strings.Builder
	u.Out = &text
	render(u)
	if tty, ok := a.console.out.(*os.File); ok {
		state, err := unix.IoctlGetTermios(int(tty.Fd()), getTermiosRequest)
		if err != nil || state.Lflag&unix.TOSTOP != 0 {
			return
		}
	}
	// 检查后子 shell 仍可能启用 TOSTOP。仅在执行写入的线程上屏蔽 SIGTTOU。
	var block, previous shellSignalMask
	block.blockTTOU()
	runtime.LockOSThread()
	if err := shellThreadMask(shellBlock, &block, &previous); err != nil {
		runtime.UnlockOSThread()
		return
	}
	defer func() {
		// 恢复失败时不把掩码已改变的线程交回调度器。
		if shellThreadMask(shellSetMask, &previous, nil) == nil {
			runtime.UnlockOSThread()
		}
	}()
	_, _ = io.WriteString(a.console.out, text.String())
}

func (a app) launch(scope string, target activation.SwitchTarget, ns string, argv []string) (err error) {
	l, err := a.runtime.Open(scope, target, ns)
	if err != nil {
		return err
	}
	if scope == "session" && a.local {
		return view.New(a.out, a.lang).Result("Switched session", target.ID, presentation.Success)
	}
	interactive := a.interactiveShell(scope)
	defer func() {
		if e := a.runtime.Close(l); e != nil {
			if err == nil {
				err = e
				if interactive {
					err = fmt.Errorf("Session cleanup failed: %w", e)
				}
			} else if interactive {
				a.writeShellPrompt(func(u view.UI) { u.Note(a.lang.Text("Session cleanup failed"), presentation.Warning) })
			} else {
				view.New(a.console.out, a.lang).Note(a.lang.Text("Session cleanup failed"), presentation.Warning)
			}
		}
	}()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.stdin, a.out, a.console.out
	cmd.Env = append(os.Environ(), "KUBECONFIG="+l.Path, "KUBENAV_SESSION="+l.ID)
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGQUIT)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return err
	}
	// 等待进程异常退出后，仍在运行的直接子进程继续持有副本。
	if err := a.runtime.Attach(l, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	l.Owner = cmd.Process.Pid
	if interactive {
		a.writeShellPrompt(func(u view.UI) {
			u.Result("Entered isolated shell", l.Name, presentation.Success)
			u.Fields(presentation.Indent, interaction.Field("Namespace", interaction.NamespaceLabel(a.lang, l.Namespace, l.Namespace == "")))
			u.Note(a.lang.Text("use and ns affect only this copy. Type exit to return."), presentation.Plain)
		})
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			if interactive {
				a.writeShellPrompt(func(u view.UI) { u.Note(a.lang.Text("Returned to the parent shell."), presentation.Plain) })
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return err
			}
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				return childStatus(128 + int(status.Signal()))
			}
			return childStatus(exit.ExitCode())
		}
	}
}
