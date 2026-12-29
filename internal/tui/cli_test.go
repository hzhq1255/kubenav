package tui_test

import (
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/tui"
)

func init() {
	tui.SetCLIForTest(commands.Execute)
}
