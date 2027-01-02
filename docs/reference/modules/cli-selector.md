# CLI 选择器

> 核对基准：2027-01-01 / 0.7.1 选择器

环境和命名空间编号菜单写入 stderr。菜单或提问未完整写出时返回错误，不消费本轮选择答案；命名空间菜单仍保留查询前的输入检查。

`internal/cli/selector` 负责 CLI 内联屏幕与编号菜单。[命令根包](commands.md)为 `Picker` 提供控制台、输入终端标志和候选来源。仅当输入和提示流均为终端且 `TERM != dumb` 时尝试屏幕选择，否则直接使用编号菜单。尝试屏幕后只有 `ErrUnavailable` 触发编号回退。取消选择返回 `interaction.ErrCancelled`，不再打开菜单。两种方式均不占用 stdout。

## 环境选择

`aurora.go` 绘制环境与命名空间选择器的标题、搜索、焦点行和按键提示。高亮使用[共用呈现规则](presentation.md)，不改变候选来源、匹配字段和提交目标。环境选择器居中限宽，常驻搜索栏，摘要固定在页脚上方。页大小按实际剩余行数计算。

`Picker.Entry` 和 `WithTitle` 读取目录，`From` 复用探测已有的候选。`Target` 在非空查询唯一命中时只返回 ID；经菜单选择后返回 ID、名称和所见摘要，供切换时复核。

`GlobalTarget` 仅供全局切换使用，记录菜单绘制时读取的默认 ID，在选择返回后复核。环境选择器从 96 列起并排展示名称、API 来源和 context，先给长名称与 context 分配空间，再加入分组等次要列。

- `selector.go` 的 `choose` 接收目录条目，在屏幕初始化成功后读取默认 ID。全屏和编号菜单调用 [`PickerSearch`](environment.md) 在原始字段中逐词筛选。确认时返回原条目，保留 ID、名称和摘要。主表按共享列序排列，context 作为选择专用列放在末尾，用户引用保留在摘要和详情中。
- `selector_layout.go` 分配列宽，名称尾截冲突时尝试中截，按整行复查冲突。查询变化时，只有候选索引序列和可用宽度均未变化才复用排版，命中仍实时重绘。两种菜单都只展示 API 来源和固定的配置无效提示。
- `selector_panel.go` 绘制摘要、详情和帮助。长名称占用摘要首行时，次行在 API 来源后优先补能放下的命名空间。`Picker.Switching` 让 `use` 列表和帮助显示「Enter 切换」，其他入口保留选择语义。
- `numbered.go` 的 `chooseNumbered` 通过[控制台](cli-console.md)读取答案。筛选不改变编号，只能选择仍显示的编号；完整 ID 可在初始候选中匹配。无效选择仅在终端输入时重试。
- 按键、粘贴、最小尺寸和行式回退见[切换契约](../cli/use.md#选择器与行式回退)。布局变更核对[四档视觉基线](cli-selector/visual/selector.md)。

## 命名空间选择

`namespace_picker.go` 的 `chooseNamespace` 通过 `NamespaceSource` 读取本地候选。读取失败直接返回错误。屏幕先展示本地列表，再异步请求服务端候选，刷新时携带本地目标快照。在线更新保留筛选词和仍可见的焦点名称；离线时保留本地候选。

首次绘制前按当前命名空间定位，展示本地候选携带的 context、作用域和筛选计数。16 行起常驻搜索框，矮屏输入后显示搜索词。焦点名称被截断时预留完整摘要行。确认前核对焦点与本帧实际显示的名称。`?` 切换帮助，帮助中的回车不提交。

环境和命名空间选择器共用 `canConfirmFrame`：确认前核对最小尺寸、屏幕缓存和绘制尺寸。有控制终端时再读取实际窗口尺寸，读取失败或尺寸不符均忽略本次确认，仍可取消。

`Picker.Namespace` 在编号选择前先检查输入，遇到 EOF 时直接提示指定名称，不查询集群。`chooseNumberedNamespace` 复用屏幕的来源提示。当前名称为空时按 `default` 标记，选择后返回原始名称。`Picker` 将名称与对应的目标快照一起返回给 [ns](../cli/ns.md)，再由 [activation](activation.md) 复核并写入。

## 验证

`go test -race ./internal/cli/selector ./internal/commands -run 'Selector|Picker|Namespace|Numbered'` 覆盖模拟屏幕、视觉基线、粘贴与取消、异步刷新、编号回退和同名条目 API 路径脱敏。
