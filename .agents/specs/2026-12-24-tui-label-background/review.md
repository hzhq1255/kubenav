# 管理信息输入框背景复核

基线 `21593ee`。**通过，P0/P1 为 0。** 依据[终端设计规范](../../../docs/design.md)和[编码规则](../../../docs/coding-rules.md)，这是恢复既有默认背景约定，不改变命令或机器协议，无需改契约和 Skill。

- `internal/terminal/tui_dialog.go:117–128`：tview v0.42.0 的 `InputField` 还会绘制内部 `TextArea`，仅设置外层背景时标签区域仍为黑色。用已有的 `SetFormAttributes` 初始化内层背景，保留主题前景、自动标签宽度、输入区默认色及路径选区反显处理。没有全局修改 tview 调色板。
- `internal/terminal/tui_test.go:34–61`：直接检查绘制后的标签文字和颜色，覆盖中英文、焦点前缀、空格、60/80/120 列和无色主题。修改前 60 列首格实际为 `teal/black`，修正后背景为终端默认色。
- `internal/commands/activation/switch.go:221` 和 `internal/terminal/table_test.go:60`：星号按默认路径在当前库中的归属判定，不按条目名称或 API 地址猜测。保持原逻辑。
- 无新增依赖、用例、锁、写入或确认分支。定向 Go 测试、依赖方向与文档检查通过。未在用户的终端主题中实测；完整检查和独立复核另记于 PR。
