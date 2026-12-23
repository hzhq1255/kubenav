package terminal

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// OpenSSH 从控制终端读取口令。后台进程、重定向和仅有伪造 Fd 的流都不能交接。
func (a app) canAuthenticateSSH(output io.Writer) bool {
	if !isTerminal(a.stdin) || !isTerminal(output) {
		return false
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer tty.Close()
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}

func sshContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

func (a app) collectCLIImport(request importRequest) (importconfig.ImportDraft, []importconfig.ImportProblem, error) {
	ctx := context.Background()
	if request.source.Kind == importconfig.SSHHost && a.canAuthenticateSSH(a.console.out) {
		var stop context.CancelFunc
		ctx, stop = sshContext(ctx)
		defer stop()
		a.importer = a.importer.WithSSHHandoff(authenticateSSH)
		// 连接存活期间也要能中断编号选择，避免 Ctrl-C 留下控制目录。
		a.console.in = bufio.NewReader(sshChoiceReader{ctx, a.console.in, int(a.stdin.(*os.File).Fd())})
	}
	return collectImport(ctx, a.importer, request.source, request.metadata,
		importSelection{names: request.contexts, all: request.all, choose: a.chooseContexts})
}

type sshChoiceReader struct {
	ctx context.Context
	in  *bufio.Reader
	fd  int
}

func (r sshChoiceReader) Read(p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(r.fd), Events: unix.POLLIN}}
	for r.in.Buffered() == 0 {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := unix.Poll(fds, 100)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 {
			break
		}
	}
	return r.in.Read(p)
}

func authenticateSSH(ctx context.Context, connect func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return errors.New("SSH authentication requires an interactive terminal")
	}
	defer tty.Close()
	fd := int(tty.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return errors.New("cannot save terminal state for SSH authentication")
	}
	err = connect()
	// 超时强制终止 OpenSSH 时，它可能来不及恢复回显。
	if term.Restore(fd, state) != nil {
		return errors.New("cannot restore terminal after SSH authentication")
	}
	return err
}

func (u *terminalUI) readSource(ctx context.Context, kind importconfig.SourceKind, read func(context.Context, importconfig.Importer) error) error {
	importer := u.backend.importer
	if kind == importconfig.SSHHost && u.backend.canAuthenticateSSH(u.backend.out) {
		var stop context.CancelFunc
		ctx, stop = sshContext(ctx)
		defer stop()
		importer = importer.WithSSHHandoff(u.authenticateSSH)
	}
	return read(ctx, importer)
}

func (u *terminalUI) authenticateSSH(ctx context.Context, connect func() error) error {
	return u.withSuspendedScreen(ctx, func() error { return authenticateSSH(ctx, connect) })
}

func (u *terminalUI) withSuspendedScreen(ctx context.Context, foreground func() error) error {
	var err error
	u.screen.QueueUpdate(func() {
		if err = ctx.Err(); err != nil {
			return
		}
		// tview.Application.Suspend 不返回 Resume 的错误，必须在事件循环里分别检查。
		s := u.activeScreen
		if s == nil || s.Suspend() != nil {
			err = errors.New("cannot suspend terminal for SSH authentication")
			return
		}
		err = foreground()
		if s.Resume() != nil {
			u.terminalErr = errors.New("cannot restore terminal after SSH authentication")
			err = u.terminalErr
		}
	})
	return err
}
