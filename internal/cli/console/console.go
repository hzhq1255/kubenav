package console

import (
	"bufio"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

// MenuInput 每次最多读取一个字节，把选择行后的输入留给确认或子进程。
type MenuInput struct{ io.Reader }

func (m MenuInput) Read(p []byte) (int, error) {
	return m.Reader.Read(p[:min(1, len(p))])
}

type Console struct {
	In   *bufio.Reader
	Out  io.Writer
	Lang locale.Language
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

func (c Console) Confirm(prompt string) error {
	answer, err := c.Ask(prompt + c.Lang.Text(" [y/N] "))
	if err != nil {
		return err
	}
	if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") && !(c.Lang == locale.SimplifiedChinese && answer == "是") {
		return interaction.ErrCancelled
	}
	return nil
}
