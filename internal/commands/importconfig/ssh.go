package importconfig

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

const DefaultRemotePath = "/root/.kube/config"

var sshHost = regexp.MustCompile(`^[A-Za-z0-9_.:@%+\[\]-]+$`)

var errSSHRead = errors.New("SSH read failed; check host, authentication, host key and remote file permissions")

// 仅在接收用户输入时展开一次 ~/；已存路径里的 ~ 是普通文件名。
func newSSHSource(host, remote string) (source, error) {
	if remote == "" {
		remote = DefaultRemotePath
	}
	if strings.HasPrefix(remote, "~") && !strings.HasPrefix(remote, "~/") {
		return source{}, errors.New("invalid SSH path; use an absolute path or a path relative to the remote home")
	}
	if rest, ok := strings.CutPrefix(remote, "~/"); ok {
		remote = strings.TrimLeft(rest, "/")
	}
	return sshSource(host, remote)
}

func sshSource(host, remote string) (source, error) {
	if !sshHost.MatchString(host) || strings.HasPrefix(host, "-") {
		return source{}, errors.New("invalid SSH destination; use an OpenSSH host alias, address or user@host")
	}
	if strings.ContainsAny(remote, "\x00\r\n") {
		return source{}, errors.New("invalid SSH path; use an absolute path or a path relative to the remote home")
	}
	_, file := path.Split(remote)
	if file == "" || file == "." || file == ".." {
		return source{}, errors.New("SSH path must specify a file")
	}
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		return source{}, errors.New("OpenSSH client executable not found")
	}
	source := source{
		origin:    catalog.ImportKey(model.Source{Kind: string(SSHHost), Locator: host, Path: remote}),
		ssh:       ssh,
		suggested: host,
		resolve: func(command string) (string, error) {
			// 绝对路径和通过 PATH 查找的程序可在本机配置；远端相对路径没有对应的本地源目录。
			if strings.ContainsRune(command, '/') && !path.IsAbs(command) {
				return "", errors.New("relative remote exec command is not portable; use a PATH command or an absolute path")
			}
			return command, nil
		},
	}
	return source, nil
}

func sshQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func (s *source) bindSSH(ctx context.Context, control *sshControl) error {
	ssh, host := s.ssh, s.origin.Locator
	run := func(ctx context.Context, remoteCommand string) ([]byte, error) {
		return sshRun(ctx, ssh, host, control, remoteCommand)
	}
	dir, file := path.Split(s.origin.Path)
	// 每次 SSH 调用都会重新进入登录目录，只有根目录无需固定。
	if dir != "/" {
		if dir == "" {
			dir = "."
		} else if !path.IsAbs(dir) {
			dir = "./" + dir // 避免 cd 将路径当作选项或使用 CDPATH。
		}
		data, err := run(ctx, "cd -P "+sshQuote(dir)+" && pwd -P")
		if err != nil {
			return err
		}
		physical, ok := strings.CutSuffix(string(data), "\n")
		if !ok || !path.IsAbs(physical) || !utf8.ValidString(physical) || strings.ContainsAny(physical, "\x00\r\n") || path.Clean(physical) != physical {
			return errSSHRead
		}
		dir = strings.TrimSuffix(physical, "/") + "/"
	}
	s.read = func(ctx context.Context, reference string) ([]byte, error) {
		if reference == "" {
			reference = file
		}
		if !path.IsAbs(reference) {
			reference = dir + reference
		}
		return run(ctx, "cat < "+sshQuote(reference))
	}
	return nil
}

func sshRun(ctx context.Context, ssh, host string, control *sshControl, remoteCommand string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// 允许复用已有控制连接，但不能由批量读取创建驻留的主进程。
	args := []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-oControlMaster=no", "-oControlPersist=no"}
	if control != nil {
		args = append(control.readOptions(), "-T")
	}
	command := exec.CommandContext(ctx, ssh, append(args, "--", host, remoteCommand)...)
	command.Env = sshEnvironment()
	// 非交互读取及其代理都不能再打开调用者的控制终端。新会话也有独立进程组。
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = time.Second
	var data sshOutput
	command.Stdout = &data
	if err := command.Run(); err != nil {
		switch {
		case data.oversize:
			return nil, errors.New("remote file exceeds 16 MiB")
		case ctx.Err() != nil:
			return nil, errors.New("SSH read timed out")
		default:
			return nil, errSSHRead
		}
	}
	return data.buf.Bytes(), nil
}

type sshOutput struct {
	buf      bytes.Buffer
	oversize bool
}

func (w *sshOutput) Write(data []byte) (int, error) {
	if w.buf.Len()+len(data) > kube.MaxConfigBytes {
		w.oversize = true
		return 0, errors.New("remote file exceeds limit")
	}
	return w.buf.Write(data)
}
