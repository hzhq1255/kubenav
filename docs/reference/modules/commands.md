# `internal/commands`

> 核对基准：2026-12-28 / 0.6.0 D2b 编辑与删除

## 职责

`root.go` 创建命令树。`NewRoot` 按 `Options` 中每个命令的依赖注册 [ls](../cli/ls.md)、[show](../cli/show.md)、[current](../cli/current.md)、[path](../cli/path.md)、[edit](../cli/edit.md) 和 [rm](../cli/rm.md)，再注册[终端层](terminal.md)传入的其他命令。`Find` 按完整名称查找可见命令。

## 接口与边界

注册时不读取目录、不访问终端。离线帮助、Schema 和补全元数据可用空业务依赖构造命令树。标准流绑定、离线选项识别、帮助与退出码仍在终端层。

## 常见改动

命令声明、用例调用和输出分派放入对应子包的 `command.go`。多条命令复用的参数能力见 [cli](cli.md)。子命令只接收执行所需的接口和回调，避免传入整个应用实例。

## 验证

`go test ./internal/commands/... ./internal/terminal -run 'List|Show|Catalog|Current|Path|Shell|Edit|Remov|Preview|Cobra|Schema|Help|Command|Machine' -count=1`。注册变更还需对照旧版帮助、标志元数据、补全、诊断与退出码。
