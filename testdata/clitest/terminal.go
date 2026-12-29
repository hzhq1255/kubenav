package clitest

import (
	"bytes"
	"io"
	"os"
	"testing"
)

type Output struct {
	io.Writer
	Width int
}

func (w Output) TerminalWidth() int { return w.Width }

type TTY struct{ bytes.Buffer }

func (*TTY) CLIColorEnabled() bool { return true }

func AllowColor(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
}
