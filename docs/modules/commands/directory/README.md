# `internal/commands/directory`

> 核对基准：2026-12-24 / 0.5.0 V09

[源码](../../../../internal/commands/directory) · [模块索引](../../README.md) · [`ls`](ls.md) · [`show`](show.md) · [`edit`](edit.md)

目录读模型、搜索筛选和按 ID 的管理信息更新。`ls`、`show` 和 `edit` 共用这里的条目描述、候选规则和写入前复核。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 在库事务内列出条目并生成读模型 `Item` | 探测集群、保存探测历史或改写 YAML |
| 读取当前受管文件并报告配置问题，不接管摘要 | 决定列表列、字段顺序或本地化 |
| 按查询、分组、标签、命名空间、context 和探测状态过滤 | 解析 CLI 参数或渲染选择器 |
| 按 ID 或名称给出候选，并保持原顺序 | 生成 ID、管理锁或提交多条目批次 |
| 校验并提交管理信息更新 | 修改摘要、凭据或探测历史 |

## 边界与不变量

- **只读视图不接管。** `Catalog` 和 `Item` 用 `managed.InspectCurrent` 读取当前文件；`Item.ViewedDigest` 标识展示时的文件内容，不会覆盖目录摘要。配置问题放在 `Item.ConfigProblem`，读模型仍返回该条目。写入路径才使用 `managed.Reconcile`。
- **状态优先级固定。** `Item.Status()` 依次返回：配置问题 → `invalid config`；无探测记录 → `not probed`；否则为历史 `Probe.Status`。当前配置问题不写成一次历史探测，二者在 `Item` 中分字段保留。
- **可用性只用于人读列表。** `Item.Availability(now)` 优先把配置问题判为不可用。`ViewedDigest` 与目录摘要不同、时间缺失、在未来或已满 24 小时均返回未知，其余返回最近一次整体结论。调用方为同一份列表传入同一时刻；不修改历史，不参与 `--status` 筛选。
- **读模型是数据，不是界面。** `Item` 暴露 `Server`、`Cluster`、`User`、`Namespace`、`Dependencies`、`ConfigProblem` 和 `NamespaceImplicit`；列选择、断点、颜色、字段顺序和中英文措辞属于 `internal/terminal`。CLI `show` 和 TUI 详情使用的 `entryDetails` 也在终端层从 `Item` 生成，本包不返回该视图类型。
- **列表顺序稳定。** `Catalog` 按显示名称的忽略大小写值稳定排序；`Candidates` 不重排。
- **候选规则分层。** 查询为空返回全部；ID 完全匹配优先；名称忽略大小写完全匹配返回全部同名项；否则退回 `Filter{Query: query}.Apply`。`Filter` 是值对象，`Apply` 先按分组、状态、命名空间和 context 做忽略大小写的精确匹配，再要求每个标签都能忽略大小写命中条目标签（空标签跳过），最后要求每个搜索词按顺序模糊命中 `catalog.Entry.Matches`。所有条件按 AND 组合，返回新切片且不改变原顺序。
- **编辑只改管理信息。** `Edit` 和 `EditBatch` 共用 `applyMetadata`。一次事务内按 ID 复核全部原管理信息，包括预览中未变化的条目。全部通过才在最新记录上设置管理信息，调用一次 `Apply`，不传 `Data`，保留期间更新的摘要和探测结果。
- **批量范围。** `PreviewBatch` 保留选择顺序，仅修改分组和标签。`EditBatch` 拒绝空批次、重复 ID、名称或描述变化以及无效元数据。复核全部条目后只提交有变化的项，没有变化时不调用 `Apply`。
- **过期选择不自动重试。** 条目消失或管理信息在预览后变化时返回错误，要求重新选择或重新编辑。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Directory`、`New` | 目录读取与编辑用例 |
| `Entries()` | 原始条目列表；供补全、批量探测和编辑建议等使用 |
| `Catalog()` | 生成 `Item` 并按名称排序 |
| `Item(id)` | 按 ID 读取单个条目，返回当前配置问题 |
| `ConfigPath(id)` | 返回受管文件路径；不读取文件 |
| `Edit(original, metadata)` | 校验、复核并提交管理信息更新 |
| `PreviewBatch(originals, edit)` | 按勾选快照生成分组、标签的逐项预览 |
| `EditBatch(changes)` | 在同一事务复核并保存整批管理信息 |
| `Item` | 条目 + 当前文件详情 + `ConfigProblem`；`Status()` 给出列表状态 |
| `Filter` | 筛选条件值对象：`Query`、`Group`、`Status`、`Namespace`、`Context` 与 `Tags` |
| `Apply(items)` | 按 `Filter` 做只读筛选；返回新切片，保持原顺序 |
| `Candidates(items, query)` | 选择器的 ID/名称优先候选规则 |

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增读模型字段 | 从 `kube.Details` 或条目派生；同步 CLI/TUI 的字段选择，不在本包写文案 |
| 改状态或筛选 | 保持“配置问题优先于历史探测”；同步 `ls` 的 `--group`/`--tag`/`--namespace`/`--context`/`--status` 契约和测试 |
| 改候选规则 | 说明 ID、同名、模糊匹配的优先级；不能把歧义静默选第一条 |
| 改编辑写入 | 保持元数据校验和提交前一致性检查；需要改凭据时另走导入或刷新路径 |
| 新增批量读取 | 尽量在同一个库事务内完成，避免列表各条目看到不同快照 |

## 验证

- `go test ./internal/commands/directory -count=1`
- 覆盖：空库、配置问题与历史探测并存、同名候选、ID 精确匹配、分组/标签/命名空间/context/状态筛选、编辑无变化、编辑后条目消失或元数据变化
- 60/80/120 列的显示断言在 `internal/terminal` 的列表和选择器测试中验证，不在本包重复

## 相关文档

- [架构设计：命令归属](../../../architecture.md#命令归属)
- [架构设计：用例与界面](../../../architecture.md#用例与界面)
- [`internal/catalog`](../../catalog/README.md)
- [`internal/managed`](../../managed/README.md)
- [`internal/terminal`](../../terminal/README.md)
