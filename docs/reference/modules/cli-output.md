# `internal/cli/output`

> 核对基准：2026-12-31 / 0.7.0 终端进度

## 输出与写入检查

`Operation.ProgressWidth` 每次读取原始流的当前宽度，实际终端还要核对前台进程组。不可着色、后台、无法取宽或之前写入失败时返回零，调用方跳过进度输出。

`Output` 绑定 stdout、stderr 和本次调用的语言。`Result()` 写 stdout，`Message()` 写 stderr。每次操作先从原始流读取宽度和颜色能力，再给 [view.UI](cli-view.md) 配置独立的写入器。包装后的流不能用于终端交接。

一次操作保留首次错误。写入字节不足且没有返回错误时记为 `io.ErrShortWrite`，后续写入不再到达该流。另一操作仍能报告诊断。`Err()` 返回写入错误；`CheckPreview()` 将不完整预览转为失败。菜单、预览与提问分别检查，失败时不读取依赖该输出的答案。

## 格式和退出状态

`Operation.ExplicitError()` 仅用于兼容 [shell 原地切换](../cli/shell.md) 的通知，区分底层主动返回的错误与内部检测到的无错误短写。两者都会停止后续写入。检查完整性使用 `Err()`。

`Formats.Parse` 区分省略选项和显式空值，忽略首尾空白与大小写。省略时使用人读格式。`WithTable` 供 [ls](../cli/ls.md) 使用，允许空值、`table`、`json` 和 `yaml`；`Structured` 供 [show](../cli/show.md)、[current](../cli/current.md) 和 [probe](../cli/probe.md) 使用，显式值只允许 `json` 和 `yaml`。

- `Human` 将展示数据交给排版函数。人读查询结果写入失败时停止本次输出，保留原业务退出状态。
- `Machine` 只接收条目、条目列表、当前配置或探测列表的公开投影，默认交给 [protocol](protocol.md) 编码。`WithMachinePrinter` 仅替换本次输出的编码函数，仍检查格式和写入错误。失败时不重复查询、探测或保存，不追加人读内容。
- `Raw` 原样写出调用方提供的字节。换行和字段由命令负责。`path`、`current --get-*` 要求完整写入，`current --prompt` 保留提示符的退出约定。

命令决定写入错误是否影响退出状态。`ns` 和 `repair` 提交后结果写入失败会返回 `1`，已完成的提交仍然有效。普通成功通知失败不触发重试。子进程标准流由 [process](cli-process.md) 透传。

## 验证

`go test ./internal/cli/... ./internal/commands/... ./tests/integration -run 'Printer|Preview|Output|ShortWrite|ShortResult|Machine|Menu' -count=1`。分别核对首次失败、短写、输入余量、双流、状态及提交结果。
