# `internal/common/errs`

> 核对基准：2026-12-30 / 0.6.2 输出与诊断

## 公开诊断与原因链

`New`、`Newf` 创建可公开的说明，`Wrap`、`Wrapf` 另保留底层原因。模板必须固定，参数只接受已审核的字符串、整数和固定原因键 `MessageKey`。禁止把下游错误、配置片段或凭据填进模板。原因链供程序识别，`Diagnostic` 只包含模板、参数和可选目标标识。

`Diagnostics` 只取外层明确选择的诊断，不穿透安全说明。`Target` 给已有诊断附加目标；`Join` 按传入顺序合并公开行，保留各项原因。没有可公开说明时，由 [interaction](interaction.md) 选择安全回退。

## 状态与呈现

`Primary` 沿单一原因或组合错误的第一项查找主错误，遇到明确的公开错误即停止。清理错误、内部取消或子进程状态不能改写已经选定的主失败。退出码由 [commands](commands.md) 决定。该包不做翻译、界面转义或标准流写入。

## 验证

`go test ./internal/common/errs ./internal/interaction ./internal/commands -run 'Diagnostic|Cancel|Cleanup|Status' -count=1`。同时核对原因可识别、外层说明优先、目标顺序和敏感内容不外泄。
