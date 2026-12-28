# `internal/commands`

> 核对基准：2026-12-28 / 0.6.0 D3a 默认切换与全屏入口

## 职责

`root.go` 创建命令树。`NewRoot` 按 `Options` 中各命令的依赖注册子包命令，再注册[终端层](terminal.md)传入的其他命令。`Find` 按完整名称查找可见命令。各子包对应的命令契约见[索引](../README.md)。

`commands/import` 的 Go 包名为 `importcmd`。导入和刷新共用该命令，来源、初始元数据、上下文名称和全选标记分别传给终端采集函数。命令参数结构留在子包内。

`commands/probe` 使用 `probe.Observation` 探测当前配置或受管目标。机器模式按目标顺序返回 `Diagnostics`，每项保留独立的脱敏消息。人读结果由终端回调排版。

`commands/use` 提供裸命令与显式切换共用的名称和执行流程。`commands/tui` 只接收启动函数，终端检查与全屏依赖组装留在终端层。

## 接口与边界

注册时不读取目录、不访问终端。离线帮助、Schema 和补全元数据可用空业务依赖构造命令树。标准流绑定、离线选项识别、帮助与退出码仍在终端层。

## 常见改动

命令声明、用例调用和输出分派放入对应子包的 `command.go`。多条命令复用的参数能力见 [cli](cli.md)。子命令只接收执行所需的接口和回调，避免传入整个应用实例。

## 验证

`go test ./internal/commands/... ./internal/terminal -count=1`。注册变更还需对照旧版帮助、标志元数据、补全、诊断与退出码。
