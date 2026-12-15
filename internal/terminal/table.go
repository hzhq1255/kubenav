package terminal

import (
	"io"
	"os"

	"github.com/rivo/uniseg"
	"golang.org/x/term"
)

func cellWidth(value string) int {
	return uniseg.StringWidth(value)
}

func currentMark(id, defaultID string) string {
	if id != "" && id == defaultID {
		return "*"
	}
	return ""
}

// 表格也会写入 TUI 弹窗的缓冲区，此时宽度由弹窗而非 stdout 决定。
type tableOutput struct {
	io.Writer
	width int
}

func tableOutputWidth(out io.Writer) int {
	switch out := out.(type) {
	case interface{ terminalWidth() int }:
		return out.terminalWidth()
	case tableOutput:
		return out.width
	case *os.File:
		width, _, _ := term.GetSize(int(out.Fd()))
		return width
	default:
		return 0
	}
}

func colorEnabled(out io.Writer) bool {
	if plainColors() {
		return false
	}
	if tty, ok := out.(interface{ isTTY() bool }); ok {
		return tty.isTTY()
	}
	return isTerminal(out)
}

const (
	sgrReset  = "\x1b[0m"
	sgrBold   = "\x1b[1m"
	sgrDim    = "\x1b[2m"
	sgrRed    = "\x1b[31m"
	sgrGreen  = "\x1b[32m"
	sgrYellow = "\x1b[33m"
)
