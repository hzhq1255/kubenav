# `internal/terminal/locale`

> 核对基准：2026-12-25 / 工作区语言选择与诊断

[源码](../../../../internal/terminal/locale) · [模块索引](../../README.md) · [终端入口](../README.md)

`Select` 解析语言设置。自动模式按 `LC_ALL`、`LC_MESSAGES`、`LANG` 查找首个非空值。`Language.Text` 使用 `zh.go` 的中文表，未翻译时保留原文。`WithMessage` 替换对外诊断并保留原错误链；调用方负责选择可公开的文案。

`ProbeStatuses` 提供筛选项，`CanonicalProbeStatus` 识别历史中文状态。机器枚举、配置字段和 shell 协议绕过翻译。修改后运行 `go test ./internal/terminal/... -run 'Language|ProbeDiagnostic|SchemaHelp'`。
