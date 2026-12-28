package importcmd

import (
	"context"
	"io"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type Collector struct {
	Menu     Menu
	Input    io.Reader
	Importer importing.Importer
}

func (c Collector) Collect(source importing.ImportSource, metadata model.Metadata, names []string, all bool) (importing.ImportDraft, []importing.ImportProblem, error) {
	ctx := context.Background()
	if source.Kind == importing.SSHHost {
		// 批量读取也会创建独立会话；只向 CLI 发信号时必须通过上下文回收 SSH。
		var stop context.CancelFunc
		ctx, stop = interaction.SSHContext(ctx)
		defer stop()
		if console.CanAuthenticateSSH(c.Input, c.Menu.Out) {
			c.Importer = c.Importer.WithSSHHandoff(console.AuthenticateSSH)
		}
		// 监听信号期间，终端和管道中的编号选择都必须可中断。
		c.Menu.Console = c.Menu.SSHChoice(ctx, c.Input)
	}
	// SSH 选择器使用上面临时替换的输入流，确认仍由原控制台读取。
	return interaction.CollectImport(ctx, c.Importer, source, metadata,
		interaction.ImportSelection{Names: names, All: all, Choose: c.Menu.ChooseContexts})
}
