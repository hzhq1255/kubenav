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

func ColorEnabled(out io.Writer) bool {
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
	SGRBold   = "\x1b[1m"
	SGRDim    = "\x1b[2m"
	SGRRed    = "\x1b[31m"
	SGRGreen  = "\x1b[32m"
	SGRYellow = "\x1b[33m"
)
