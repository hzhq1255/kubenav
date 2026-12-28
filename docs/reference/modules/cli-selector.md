# CLI 选择器

> 核对基准：2026-12-28 / 0.6.0 E1j CLI 选择器

`internal/cli/selector` 负责 CLI 内联屏幕。由[终端](terminal.md)选择交互方式，传入语言和候选来源。屏幕不可用时，终端按 `ErrUnavailable` 回退到编号菜单。取消选择返回 `interaction.ErrCancelled`，不再打开菜单。屏幕交互不占用 stdout。

## 环境选择

- `selector.go` 的 `Choose` 接收目录条目，在屏幕初始化成功后读取默认 ID。按原始字段逐词筛选，确认时返回原条目，保留 ID、名称和摘要。`Words`、`Matches` 也用于编号菜单。
- `selector_layout.go` 分配列宽，区分同名或截断后相同的候选。`Server` 只展示 API 来源，`Status` 只提示配置无效。`selector_panel.go` 绘制摘要、详情和帮助。
- 按键、粘贴、最小尺寸和行式回退见[切换契约](../cli/use.md#选择器与行式回退)。布局变更核对[四档视觉基线](cli-selector/visual/selector.md)。

## 命名空间选择

`namespace_picker.go` 的 `ChooseNamespace` 通过 `NamespaceSource` 读取本地候选。读取失败直接返回错误。屏幕先展示本地列表，再异步请求服务端候选，刷新时携带本地目标快照。在线更新保留筛选词和仍可见的焦点名称；离线时保留本地候选。`NamespaceHint` 也为编号菜单提供来源提示。

确认后返回名称与原目标快照，[ns](../cli/ns.md) 将它们交给 [activation](activation.md) 复核并写入。

## 验证

`go test -race ./internal/cli/selector ./internal/terminal -run 'Selector|Picker|Namespace'` 覆盖模拟屏幕、视觉基线、粘贴与取消、异步刷新、编号回退和同名条目 API 路径脱敏。
