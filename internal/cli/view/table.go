package view

import (
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/presentation"
	"golang.org/x/term"
)

// IsTerminal 仅认可真实终端文件，排版用的宽度和颜色能力不能用于前台交接。
func IsTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func tableOutputWidth(out io.Writer) int {
	switch out := out.(type) {
	case interface{ TerminalWidth() int }:
		return out.TerminalWidth()
	case *os.File:
		width, _, _ := term.GetSize(int(out.Fd()))
		return width
	default:
		return 0
	}
}

func colorEnabled(out io.Writer) bool {
	if presentation.PlainColors() {
		return false
	}
	if tty, ok := out.(interface{ CLIColorEnabled() bool }); ok {
		return tty.CLIColorEnabled()
	}
	return IsTerminal(out)
}

const (
	sgrReset  = "\x1b[0m"
	sgrBold   = "\x1b[1m"
	sgrDim    = "\x1b[2m"
	sgrRed    = "\x1b[91m"
	sgrGreen  = "\x1b[92m"
	sgrYellow = "\x1b[93m"
	sgrCyan   = "\x1b[96m"
)
