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
	if request.source.Kind == importconfig.SSHHost {
		// 批量读取也会创建独立会话；只向 CLI 发信号时必须通过上下文回收 SSH。
		var stop context.CancelFunc
		ctx, stop = sshContext(ctx)
		defer stop()
		if a.canAuthenticateSSH(a.console.out) {
			a.importer = a.importer.WithSSHHandoff(authenticateSSH)
		}
		// 监听信号期间，终端和管道中的编号选择都必须可中断。
		if in, ok := a.stdin.(*os.File); ok {
			a.console.in = bufio.NewReader(sshChoiceReader{ctx, a.console.in, int(in.Fd())})
		}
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
	// 临时选择器不能预读留给原 console 的写入确认。
	return menuInput{r.in}.Read(p)
}

func restoreSSHState(fd int, state *term.State) error {
	group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || group != unix.Getpgrp() {
		return errors.New("cannot restore SSH foreground process group")
	}
	return term.Restore(fd, state)
}

func authenticateSSH(ctx context.Context, connect func(int) error) error {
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
	err = connect(fd)
	// 超时强制终止 OpenSSH 时，它可能来不及恢复回显。
	if restoreSSHState(fd, state) != nil {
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

func (u *terminalUI) authenticateSSH(ctx context.Context, connect func(int) error) error {
	var err error
	u.screen.QueueUpdate(func() {
		if err = ctx.Err(); err != nil {
			return
		}
		if u.restoreTerminal == nil {
			err = errors.New("cannot save terminal state for SSH authentication")
			return
		}
		// tview.Application.Suspend 不返回 Resume 的错误，必须在事件循环里分别检查。
		s := u.activeScreen
		if s == nil || s.Suspend() != nil {
			err = errors.New("cannot suspend terminal for SSH authentication")
			return
		}
		// 暂停成功不保证底层终端已恢复。失败时不能输入密码，也不能把异常状态保存为下一次退出的基准。
		if u.restoreTerminal() != nil {
			u.terminalErr = errors.New("cannot restore terminal before SSH authentication")
			err = u.terminalErr
			return
		}
		if err = ctx.Err(); err == nil {
			err = connect(u.ttyFD)
		}
		if u.restoreTerminal() != nil || s.Resume() != nil {
			u.terminalErr = errors.New("cannot restore terminal after SSH authentication")
			err = u.terminalErr
		}
	})
	return err
}
