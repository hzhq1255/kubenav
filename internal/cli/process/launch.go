package process

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

type Launcher struct {
	Runtime interface {
		Open(scope string, target activation.SwitchTarget, namespace string) (activation.SessionCopy, error)
		Attach(activation.SessionCopy, int) error
		Close(activation.SessionCopy) error
	}
	In              io.Reader
	Out, ErrOut     io.Writer
	Lang            i18n.Language
	Terminal, Local bool
}

type Status int

func (s Status) Error() string { return fmt.Sprintf("child exited with status %d", s) }

func (a Launcher) interactiveShell(scope string) bool {
	if scope != "session" || !a.Terminal {
		return false
	}
	if tty, ok := a.ErrOut.(interface{ ShellForeground() bool }); ok {
		return tty.ShellForeground()
	}
	tty, ok := a.ErrOut.(*os.File)
	if !ok {
		return false
	}
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}

// 子 shell 可能已接管前台，异常退出也未必归还。已启用 TOSTOP 时跳过提示。
func (a Launcher) writeShellPrompt(render func(view.UI)) {
	u := view.New(a.ErrOut, a.Lang)
	var text strings.Builder
	u.Out = &text
	render(u)
	if tty, ok := a.ErrOut.(*os.File); ok {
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
	_ = output.Raw(a.ErrOut, text.String())
}

func (a Launcher) Launch(scope string, target activation.SwitchTarget, ns string, argv []string) (err error) {
	l, err := a.Runtime.Open(scope, target, ns)
	if err != nil {
		return err
	}
	if scope == "session" && a.Local {
		// Open 已切换当前副本。沿用原地切换通知的退出约定，不重试切换。
		u := output.New(a.Out, a.ErrOut, a.Lang).Result()
		u.Result("Switched session", target.ID, presentation.Success)
		return errs.Wrap(u.ExplicitError(), "session switched, but could not display the result")
	}
	interactive := a.interactiveShell(scope)
	defer func() {
		if e := a.Runtime.Close(l); e != nil {
			if err == nil {
				err = errs.Wrap(e, "Session cleanup failed")
				return
			}
			err = errors.Join(err, e)
			if interactive {
				a.writeShellPrompt(func(u view.UI) { u.Note(a.Lang.Text("Session cleanup failed"), presentation.Warning) })
			} else {
				output.New(a.Out, a.ErrOut, a.Lang).Message().Note(a.Lang.Text("Session cleanup failed"), presentation.Warning)
			}
		}
	}()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, a.Out, a.ErrOut
	cmd.Env = append(os.Environ(), "KUBECONFIG="+l.Path, "KUBENAV_SESSION="+l.ID)
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGQUIT)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return errs.Wrap(err, "cannot start child process")
	}
	// 等待进程异常退出后，仍在运行的直接子进程继续持有副本。
	if err := a.Runtime.Attach(l, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	l.Owner = cmd.Process.Pid
	if interactive {
		a.writeShellPrompt(func(u view.UI) {
			u.Result("Entered isolated shell", l.Name, presentation.Success)
			u.Fields(presentation.Indent, interaction.Field("Namespace", interaction.NamespaceLabel(a.Lang, l.Namespace, l.Namespace == "")))
			u.Note(a.Lang.Text("use and ns affect only this copy. Type exit to return."), presentation.Plain)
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
				a.writeShellPrompt(func(u view.UI) { u.Note(a.Lang.Text("Returned to the parent shell."), presentation.Plain) })
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return err
			}
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				return Status(128 + int(status.Signal()))
			}
			return Status(exit.ExitCode())
		}
	}
}
