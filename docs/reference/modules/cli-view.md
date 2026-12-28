# `internal/cli/view`

> 核对基准：2026-12-28 / 0.6.0 E1p 帮助与补全元数据

## 职责

按[终端界面设计规范](../../design.md)排版人读 CLI 输出。`UI` 使用 [interaction](interaction.md) 的字段、[presentation](presentation.md) 的角色和公共字格规则。命令决定展示哪些信息、何时询问和写入。

`UI.HelpLine` 按名称和缩进的显示宽度决定是否并排展示说明。窄屏或名称过长时说明另起一行。全局帮助、子命令帮助和 zsh 快捷帮助共用这条规则。

## 接口与边界

- `New` 从目标输出流读取宽度和颜色能力。未知宽度按 80 列计算，`Sized` 区分实际测得的宽度与默认值。`NO_COLOR` 和 `TERM=dumb` 禁色。
- `NewPreview` 在包装输出流之前读取终端能力。`PreviewWriter` 保留首次写入错误，短写也算失败，后续写入不再到达原流。调用方必须先检查 `Check()`，失败时禁止读取确认或提交。
- `IsTerminal` 只检查真实终端文件。自定义输出流的 `TerminalWidth` 和 `CLIColorEnabled` 仅供排版使用，不授予 SSH 或全屏前台交接能力。
- 机器输出与子进程标准流不经过该包。

## 验证

`go test ./internal/cli/view ./internal/terminal -run 'Preview|ColorEnabled|CLIViews|Layout|TerminalWidths'`。改动排版时对照 60、80、120 列及中英文、非交互、禁色和 `TERM=dumb` 输出。
