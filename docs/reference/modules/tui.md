# `internal/tui`

> 核对基准：2026-12-30 / 0.6.2 输出与诊断

## 职责

[全屏管理](../cli/tui.md)的事件循环、目录、弹窗和后台任务。[commands](commands.md) 组装 `Backend`，`commands/tui` 检查终端条件后调用 `Run`。业务操作通过用例接口完成，状态仅在全屏实例内维护。

## 接口与边界

菜单、预览和异步任务通过 [interaction.ErrorText](interaction.md) 取得安全诊断，使用当前 `Backend` 的语言。标题和短标签按 [i18n](i18n.md) 的语境取词。屏幕负责转义与排版，不引用 CLI 的输出流。

| 位置 | 职责与约束 |
| --- | --- |
| `app.go`、`backend.go` | 进入全屏前保存控制终端状态。每次读取 SSH 来源时重新检查前台资格，操作结束释放信号监听。认证时在事件循环内暂停屏幕，连接前后恢复终端；恢复失败时停止全屏，退出前重试恢复。 |
| `catalog.go`、`navigation.go` | 按稳定 ID 维护焦点、分组、筛选与勾选。重读失败时保留待定位 ID，目录只允许重读或退出。成功后恢复普通按键，不转发重读按键。重绘和调整尺寸不触发业务写入。 |
| `style.go`、`dialog.go`、`input.go`、`menu.go`、`metadata.go` | 绘制文档、表单和菜单，管理弹窗焦点与键盘输入。路径输入使用 [ui/completion](completion.md) 的共享扫描名额。 |
| `preview.go`、`actions.go`、`batch_edit.go` | 使用结构化预览和 [interaction](interaction.md) 共用字段；保留默认取消、确认后复核、目标失效时重载。 |
| `task.go` | 协调后台任务、对话框与事件循环。区分可取消的读取和不可取消的写入。 |

## 常见改动

新增操作先确定用例提供的数据和错误，再接入按键、帮助、预览与结果。涉及目录重载时验证同名条目和跨筛选勾选。涉及布局时按[终端界面设计规范](../../design.md)检查字格宽度与焦点。

## 验证

`go test -race ./internal/tui ./internal/commands -count=1`。模拟屏幕驱动和私有状态断言在本包；跨入口场景由外部测试包接入 `commands.Execute`。非交互终端的诊断由 `commands` 测试覆盖。

`app_test.go` 保留跨操作流程、空库、取消和本地化场景。探测取消见 `probe_test.go`，SSH 终端交接和取消见 `ssh_test.go`，切换目标失效见 `switch_test.go`，写入期间的操作限制见 `busy_test.go`。
