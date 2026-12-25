package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/transfer"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
)

var errCancelled = errors.New("cancelled")

type sessionRuntime interface {
	Scope() (string, error)
	Open(string, activation.SwitchTarget, string) (activation.SessionCopy, error)
	Attach(activation.SessionCopy, int) error
	Close(activation.SessionCopy) error
}

type app struct {
	console     console
	out         io.Writer
	environment activation.Environment
	namespaces  activation.Namespace
	directory   directory.Directory
	importer    importconfig.Importer
	repairer    importconfig.Repairer
	observation probe.Observation
	transfer    transfer.Transfer
	terminal    bool
	lang        locale.Language
	runtime     sessionRuntime
	lookup      pathLookup
	local       bool
	stdin       io.Reader
}

type console struct {
	in   *bufio.Reader
	out  io.Writer
	lang locale.Language
}

func (a app) fullScreenSelector() bool {
	return a.terminal && isTerminal(a.console.out) && os.Getenv("TERM") != "dumb"
}

func (c console) ask(prompt string) (string, error) {
	u := newCLIUI(c.out, c.lang)
	prefix := ""
	for u.sized && render.Width(prompt) >= u.width {
		head, tail := render.Split(prompt, max(2, u.width-render.Width(prefix)-1))
		if _, err := fmt.Fprintln(c.out, prefix+head); err != nil {
			return "", err
		}
		prefix, prompt = uiIndent, tail
	}
	if _, err := fmt.Fprint(c.out, prefix+prompt); err != nil {
		return "", err
	}
	line, err := c.in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		if err == io.EOF {
			return "", errCancelled
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (c console) confirm(prompt string) error {
	answer, err := c.ask(prompt + c.lang.Text(" [y/N] "))
	if err != nil {
		return err
	}
	if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") && !(c.lang == locale.SimplifiedChinese && answer == "是") {
		return errCancelled
	}
	return nil
}

// 避免文件名、远端数据或元数据中的控制字符影响终端。
func display(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '�'
		}
		return r
	}, value)
}

// Execute 执行命令并将结果转换为 shell 退出码。
func Execute(args []string, in io.Reader, out, stderr io.Writer) int {
	err := run(args, in, out, stderr)
	if err == nil {
		return 0
	}
	var status childStatus
	if errors.As(err, &status) {
		return int(status)
	}
	u := newCLIUI(stderr, locale.English)
	if errors.Is(err, errCancelled) {
		u.write("kubenav: ", uiIndent, display(err.Error()), uiPlain, u.sized)
		return 2
	}
	lines := []string{err.Error()}
	var diagnostics probeDiagnostics
	if errors.As(err, &diagnostics) {
		lines = diagnostics
	}
	for _, line := range lines {
		u.write(u.paint("kubenav:", uiFailure)+" ", uiIndent, display(line), uiPlain, u.sized)
	}
	return 1
}

func paths() (home, configRoot, root string, err error) {
	home, err = os.UserHomeDir()
	if err != nil {
		return "", "", "", err
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	// 保留旧目录，已有配置库与语言设置无需迁移。
	configRoot, err = filepath.Abs(filepath.Join(configHome, "kswitch"))
	if err != nil {
		return "", "", "", err
	}
	root = os.Getenv("KUBENAV_HOME")
	if root == "" {
		root = os.Getenv("KSWITCH_HOME")
	}
	if root == "" {
		root = configRoot
	}
	root, err = filepath.Abs(root)
	return home, configRoot, root, err
}
