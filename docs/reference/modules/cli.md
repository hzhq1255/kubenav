# `internal/cli`

> 核对基准：2026-12-28 / 0.6.0 D1b 根注册与目录命令

## 职责

提供 CLI 共用的命令声明、语法错误和输出格式解析。命令树由 [commands](commands.md) 注册。

## 接口与边界

- `ExactCommand` 绑定命令说明和执行函数，参数数量由执行函数检查。`FlagCommand` 将已有选项声明交给统一解析器，避免重复解析或打印用法。
- `ErrSyntax` 保留统一的语法错误身份。具体命令决定何时返回该错误。
- `ParseOutput` 忽略大小写和首尾空白，接受 `table`、`json`、`yaml`，空值按 `table` 处理。命令可进一步限制格式，例如 `show` 显式指定输出时只接受机器格式。机器编码见 [protocol](protocol.md)。

## 常见改动

只影响某个命令的选项和错误策略留在该命令。修改共用规则时同时核对 `ls`、`show`、`current` 和 `probe`。

## 验证

`go test ./internal/commands/... ./internal/terminal -run 'Cobra|Machine|Schema|Output' -count=1`，覆盖重复选项、位置参数、非法格式和离线请求。
