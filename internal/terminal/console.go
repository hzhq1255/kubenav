package terminal

import (
	"io"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/commands/path"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type app struct {
	console     console.Console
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

// Execute 执行命令并将结果转换为 shell 退出码。
func Execute(args []string, in io.Reader, out, stderr io.Writer) int {
	err := run(args, in, out, stderr)
	return commands.ExitCode(stderr, err)
}
