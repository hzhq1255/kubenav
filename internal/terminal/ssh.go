package terminal

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// OpenSSH 从控制终端读取口令。后台进程、重定向和仅有伪造 Fd 的流都不能交接。
func canAuthenticateSSH(input io.Reader, output io.Writer) bool {
	if !view.IsTerminal(input) || !view.IsTerminal(output) {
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

func (a app) collectCLIImport(source importing.ImportSource, metadata model.Metadata, names []string, all bool) (importing.ImportDraft, []importing.ImportProblem, error) {
	ctx := context.Background()
	if source.Kind == importing.SSHHost {
		// 批量读取也会创建独立会话；只向 CLI 发信号时必须通过上下文回收 SSH。
		var stop context.CancelFunc
		ctx, stop = interaction.SSHContext(ctx)
		defer stop()
		if canAuthenticateSSH(a.stdin, a.console.Out) {
			a.importer = a.importer.WithSSHHandoff(authenticateSSH)
		}
		// 监听信号期间，终端和管道中的编号选择都必须可中断。
		if in, ok := a.stdin.(*os.File); ok {
			a.console.In = bufio.NewReader(sshChoiceReader{ctx, a.console.In, int(in.Fd())})
		}
	}
	// SSH 选择器使用上面临时替换的输入流，确认仍由原控制台读取。
	return interaction.CollectImport(ctx, a.importer, source, metadata,
		interaction.ImportSelection{Names: names, All: all, Choose: a.importMenu().ChooseContexts})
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
	return console.MenuInput{Reader: r.in}.Read(p)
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
