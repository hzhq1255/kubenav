# `internal/cli`

> 核对基准：2026-12-30 / 0.6.2 输出与诊断

## 职责

提供 CLI 共用的命令声明和语法错误。命令树由 [commands](commands.md) 注册。

## 接口与边界

- `ExactCommand` 绑定命令说明和执行函数，参数数量由执行函数检查。`FlagCommand` 将已有选项声明交给统一解析器，避免重复解析或打印用法。
- `ErrSyntax` 保留统一的语法错误身份。具体命令决定何时返回该错误。
- 输出格式由命令声明允许范围，交给 [cli/output](cli-output.md) 解析。机器编码见 [protocol](protocol.md)。

## 常见改动

只影响某个命令的选项和错误策略留在该命令。修改共用规则时同时核对 `ls`、`show`、`current` 和 `probe`。

## 验证

`go test ./internal/commands/... -run 'Cobra|Machine|Schema|Output' -count=1`，覆盖重复选项、位置参数、非法格式和离线请求。
