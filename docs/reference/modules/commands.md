# `internal/commands`

> 核对基准：2026-12-29 / 0.6.0 E1y 退出码与诊断

## 职责

`root.go` 创建命令树。`NewRoot` 按 `Options` 中各命令的依赖注册全部 16 个公开子命令。`Find` 按完整名称查找可见命令。各子包对应的命令契约见[索引](../README.md)。

`Dispatcher.Execute` 将裸调用转给 `use`，执行前检查完整命令名。未知命令和选项解析错误返回 `cli.ErrSyntax`，子命令帮助使用 `WriteCommandHelp`。

`commands/zsh` 处理插件内部的[环境操作和条目补全](../cli/help.md#机器协议)。`Dispatcher` 在构造命令树前将 `__kn_env` 后的参数传给快捷入口，在构造命令树后调用 `__complete` 回调。两者均不出现在公开命令列表中。

`SkipLanguage` 按原始参数判断是否跳过语言偏好：`path`、单独的 `__complete`、`current` 加一个受支持的 Shell 字段。`__complete` 带尾随参数时仍执行补全，但会先加载偏好。

`commands/import` 的 Go 包名为 `importcmd`。导入和刷新共用该命令，来源、初始元数据、上下文名称和全选标记分别传给 `Collector.Collect`。`Menu.Source` 处理来源选择，仅本地文件使用路径编辑器。`Menu.ChooseContexts` 显示来源的上下文并解析编号。命令参数结构留在子包内。

`commands/probe` 使用 `probe.Observation` 探测当前配置或受管目标。机器模式按目标顺序返回 `Diagnostics`，每项保留独立的脱敏消息。人读结果由命令使用 [CLI 共用排版](cli-view.md) 绘制。

`commands/use` 提供裸命令与显式切换共用的名称和执行流程。`commands/tui` 检查交互条件并启动[全屏界面](tui.md)，`terminal` 组装 `Backend`。

`commands/ns` 分别调用直接切换和带目标复核的切换接口，成功后将实际变更交给终端，并返回结果输出错误。

`commands/shell` 允许交互选取目标，`commands/run` 要求精确匹配。两者共用[终端层](terminal.md)注入的启动函数，原样返回进程状态和错误。

## 接口与边界

注册时不读取目录、不访问终端。全局帮助、Schema 和补全元数据可用空业务依赖构造命令树。终端组装时绑定标准流。

`ExitCode` 接收已经本地化的执行结果。成功返回 0；`process.Status` 直接返回子进程退出码，不追加诊断；`interaction.ErrCancelled` 向 stderr 写中性提示并返回 2；其他错误返回 1。探测命令返回的 `Diagnostics` 逐行加 `kubenav:` 前缀。分类依据错误类型和身份，普通错误即使文本为 `cancelled` 也返回 1。

`WriteRootHelp` 按使用场景分组，`WriteCommandHelp` 展示单个命令的用法和可见选项。两者与 zsh 快捷帮助共用[帮助行排版](cli-view.md)。`WriteMetadata` 只接收完整的 `__command_metadata commands` 或 `__command_metadata flags COMMAND` 请求。输出顺序、未知命令和机器字段见[帮助与补全](../cli/help.md)。

`NewRoot` 为 `ls`、`show`、`current` 和 `probe` 注册 `--schema`。`OfflineSchema` 用各命令的选项集区分独立请求、选项值和 `--` 后的字面目标。独立请求由 [protocol.WriteSchema](protocol.md) 根据登记的实际输出类型生成，参数冲突返回 `cli.ErrSyntax`。详见[离线 Schema](../cli/help.md#离线-schema)。

## 常见改动

命令声明、用例调用和输出分派放入对应子包的 `command.go`。多条命令复用的参数能力见 [cli](cli.md)。子命令只接收执行所需的接口和回调，避免传入整个应用实例。

## 验证

`go test ./internal/commands/... ./internal/terminal -count=1`。注册变更还需对照旧版帮助、标志元数据、补全、诊断与退出码。
