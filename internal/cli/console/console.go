package console

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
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
	Lang locale.Language
}

func (c Console) Ask(prompt string) (string, error) {
	u := view.New(c.Out, c.Lang)
	prefix := ""
	for u.Sized && render.Width(prompt) >= u.Width {
		head, tail := render.Split(prompt, max(2, u.Width-render.Width(prefix)-1))
		if _, err := fmt.Fprintln(c.Out, prefix+head); err != nil {
			return "", err
		}
		prefix, prompt = presentation.Indent, tail
	}
	if _, err := fmt.Fprint(c.Out, prefix+prompt); err != nil {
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
