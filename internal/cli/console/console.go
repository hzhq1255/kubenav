package console

import (
	"bufio"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// MenuInput 每次最多读取一个字节，把选择行后的输入留给确认或子进程。
type MenuInput struct{ io.Reader }

func (m MenuInput) Read(p []byte) (int, error) {
	return m.Reader.Read(p[:min(1, len(p))])
}

type Console struct {
	In   *bufio.Reader
	Out  io.Writer
	Lang i18n.Language
}

func (c Console) Message() output.Operation {
	return output.New(nil, c.Out, c.Lang).Message()
}

func (c Console) Ask(prompt string) (string, error) {
	if err := c.Message().Prompt(prompt); err != nil {
		return "", err
	}
	line, err := c.In.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		if err == io.EOF {
			return "", interaction.ErrCancelled
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (c Console) ConfirmImport(prompt string) error {
	if u := c.Message(); u.Sized && !u.Dumb {
		if err := u.Note(prompt, presentation.Heading); err != nil {
			return err
		}
		return c.confirm(c.Lang.Text("  y Write  ·  Enter Cancel  > "))
	}
	return c.Confirm(prompt)
}

func (c Console) Confirm(prompt string) error {
	return c.confirm(prompt + c.Lang.Text(" [y/N] "))
}

func (c Console) confirm(prompt string) error {
	answer, err := c.Ask(prompt)
	if err != nil {
		return err
	}
	if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") && !(c.Lang == i18n.SimplifiedChinese && answer == "是") {
		return interaction.ErrCancelled
	}
	return nil
}
