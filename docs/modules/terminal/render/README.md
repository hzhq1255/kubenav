# `internal/terminal/render`

> 核对基准：2026-12-25 / 工作区字格排版

[源码](../../../../internal/terminal/render) · [模块索引](../../README.md) · [终端入口](../README.md)

`Width` 按终端字格计宽，`Split` 优先在空白处折行，`SplitLine` 可保留空白，`Clip` 支持末尾或中间省略。宽字符、组合字符按完整字素处理。传入纯文本，颜色、焦点、列预算和具体视图仍由调用方决定。

运行 `go test ./internal/terminal/... -run 'Grapheme|TerminalWidths|Picker'`，核对[选择器画面](../visual/selector.md)。
