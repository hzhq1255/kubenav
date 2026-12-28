package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type app struct {
	console     console
	out         io.Writer
	environment activation.Environment
	namespaces  activation.Namespace
	directory   environment.Directory
	importer    importing.Importer
	repairer    importing.Repairer
	observation probe.Observation
	transfer    backup.Transfer
	terminal    bool
	lang        locale.Language
	runtime     activation.Runtime
	lookup      path.Lookup
	local       bool
	stdin       io.Reader
}

type console struct {
	in   *bufio.Reader
	out  io.Writer
	lang locale.Language
}

func (a app) fullScreenSelector() bool {
	return a.terminal && view.IsTerminal(a.console.out) && os.Getenv("TERM") != "dumb"
}

func (c console) ask(prompt string) (string, error) {
	u := view.New(c.out, c.lang)
	prefix := ""
	for u.Sized && render.Width(prompt) >= u.Width {
		head, tail := render.Split(prompt, max(2, u.Width-render.Width(prefix)-1))
		if _, err := fmt.Fprintln(c.out, prefix+head); err != nil {
			return "", err
		}
		prefix, prompt = presentation.Indent, tail
	}
	if _, err := fmt.Fprint(c.out, prefix+prompt); err != nil {
		return "", err
	}
	line, err := c.in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		if err == io.EOF {
			return "", interaction.ErrCancelled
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
		return interaction.ErrCancelled
	}
	return nil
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
	u := view.New(stderr, locale.English)
	if errors.Is(err, interaction.ErrCancelled) {
		u.Write("kubenav: ", presentation.Indent, presentation.Display(err.Error()), presentation.Plain, u.Sized)
		return 2
	}
	lines := []string{err.Error()}
	var diagnostics probecmd.Diagnostics
	if errors.As(err, &diagnostics) {
		lines = diagnostics
	}
	for _, line := range lines {
		u.Write(u.Paint("kubenav:", presentation.Failure)+" ", presentation.Indent, presentation.Display(line), presentation.Plain, u.Sized)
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
