# `internal/terminal/protocol`

> 核对基准：2026-12-25 / 工作区机器输出与离线 Schema

[源码](../../../../internal/terminal/protocol) · [模块索引](../../README.md) · [终端入口](../README.md)

`ParseFormat` 接受 `table`、`json`、`yaml`，忽略大小写和首尾空白。`Catalog` 投影固定 camelCase 字段，空标签和依赖为 `[]`，探测时间为 UTC RFC3339Nano 或空串。`Current` 分别投影受管条目和全局默认引用。`Probe` 按 `probe.FailureReason` 计算结论，保持稳定枚举。`Write` 输出两空格缩进、无 HTML 转义的 JSON 或等价 YAML。

`Schemas` 提供帮助与类型，`Schema.Write` 从投影类型生成[离线 Schema](../help.md#离线-schema)。类型名进入定义和引用，重命名要对照历史二进制。参数识别和失败退出由终端入口处理。

运行 `go test ./internal/terminal/... -run 'Machine|Schema'`，按[兼容契约](../../../architecture.md#兼容契约)对照旧版字节、诊断和退出码。
