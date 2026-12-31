# `internal/cli/view`

> 核对基准：2027-01-01 / 0.7.0 终端进度与分组详情

`PrintDetails` 按调用方提供的 `Sections` 顺序添加编号与分隔线，空间不足时只显示折行标题。`VerbatimGroup` 标明哪组的前 `Verbatim` 个值折行时保留空格。未提供分组标题的详情继续用空行分组。

## 职责

`UI.Progress` 在支持 ANSI 的流上替换当前行，空串清行。调用方先通过[受检输出](cli-output.md)确认前台状态和可用宽度。

按[终端界面设计规范](../../design.md)排版人读 CLI 输出。`UI` 使用 [interaction](interaction.md) 的字段、[presentation](presentation.md) 的角色和公共字格规则。命令决定展示哪些信息、何时询问和写入。

`UI.HelpLine` 按名称和缩进的显示宽度决定是否并排展示说明。窄屏可完整放下的短说明紧跟命令，长说明另起一行。全局帮助、子命令帮助和 zsh 快捷帮助共用这条规则。

## 接口与边界

- `New` 从目标输出流读取宽度和颜色能力。未知宽度按 80 列计算，`Sized` 区分实际测得的宽度与默认值。`NO_COLOR` 和 `TERM=dumb` 禁色。
- 报表、详情、子命令帮助与操作预览共用 `ReportHeading`。品牌前缀仅在有尺寸、非 `dumb` 且能完整排下时显示。`ls`、`probe` 另用 `ReportRule` 绘制分隔线。列选择和字段归属由命令决定。
- [cli/output](cli-output.md) 在读取终端能力后包装写入器，负责首错、短写及预览完整性检查。排版函数只使用本次操作提供的 `UI`。
- `IsTerminal` 只检查真实终端文件。自定义输出流的 `TerminalWidth` 和 `CLIColorEnabled` 仅供排版使用，不授予 SSH 或全屏前台交接能力。
- 机器输出与子进程标准流不经过该包。

## 验证

`go test ./internal/cli/view ./internal/commands -run 'Preview|ColorEnabled|CLIViews|Layout|TerminalWidths'`。改动排版时对照 60、80、120 列及中英文、非交互、禁色和 `TERM=dumb` 输出。
