package tui_test

import (
	"github.com/hzhq1255/kubenav/internal/terminal"
	"github.com/hzhq1255/kubenav/internal/tui"
)

func init() {
	tui.SetCLIForTest(terminal.Execute)
}
