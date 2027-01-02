# `internal/environment`

> 核对基准：2027-01-01 / 0.7.1 搜索与高亮

目录读模型、搜索筛选和按 ID 的管理信息更新。`ls`、`show` 和 `edit` 共用这里的条目描述、候选规则和写入前复核。

`ExactID` 按完整 ID、唯一精确名称的顺序匹配。`run`、指定目标的 `path` 和机器模式 `show` 复用此规则，不执行交互式模糊选择。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 在库事务内列出条目并生成读模型 `Item` | 探测集群、保存探测历史或改写 YAML |
| 读取当前受管文件并报告配置问题，不接管摘要 | 决定列表列、字段顺序或本地化 |
| 按查询、分组、标签、命名空间、context 和探测状态过滤 | 解析 CLI 参数或渲染选择器 |
| 按 ID 或名称给出候选，并保持原顺序 | 生成 ID、管理库锁 |
| 校验并提交管理信息更新 | 在编辑管理信息时修改摘要、凭据或探测历史 |
| 从库会话中按 ID 找到条目（`Find`） | 选择条目、解析命令行或渲染详情 |
| 读取磁盘当前文件并校验单 context、引用和 context 对应关系 | 打开库锁、开启事务或写受管 YAML |
| 摘要不一致但结构有效时，把目录摘要更新为当前内容 | 决定预览内容、确认或退出码 |
| 区分“配置已损坏”和“外部修改”两类错误 | 计算备份归档或恢复布局 |

## 边界与不变量

- **只读视图不接管。** `Catalog` 和 `Item` 用 `environment.InspectCurrent` 读取当前文件；`Item.ViewedDigest` 标识展示时的文件内容，不会覆盖目录摘要。配置问题放在 `Item.ConfigProblem`，读模型仍返回该条目。写入路径才使用 `environment.Reconcile`。
- **状态优先级固定。** `Item.Status()` 依次返回：配置问题 → `invalid config`；无探测记录 → `not probed`；否则为历史 `Probe.Status`。当前配置问题不写成一次历史探测，二者在 `Item` 中分字段保留。
- **可用性只用于人读列表。** `Item.Availability(now)` 优先把配置问题判为不可用。`ViewedDigest` 与目录摘要不同、时间缺失、在未来或已满 24 小时均返回未知，其余返回最近一次整体结论。调用方为同一份列表传入同一时刻；不修改历史，不参与 `--status` 筛选。
- **读模型是数据，不是界面。** `Item` 暴露 `Server`、`Cluster`、`User`、`Namespace`、`Dependencies`、`ConfigProblem` 和 `NamespaceImplicit`；列选择、断点、颜色、字段顺序和中英文措辞属于界面层。CLI `show` 和 TUI 详情使用 `interaction.EntryDetails` 从 `Item` 生成，本包不返回该视图类型。
- **列表顺序稳定。** `Catalog` 按显示名称的忽略大小写值稳定排序；`Candidates` 不重排。
- **候选规则分层。** 查询为空返回全部；ID 完全匹配优先；名称忽略大小写完全匹配返回全部同名项；否则退回 `Filter{Query: query}.Apply`。`Filter` 是值对象，`Apply` 先按分组、状态、命名空间和 context 做忽略大小写的精确匹配，再要求每个标签都能忽略大小写命中条目标签（空标签跳过），最后要求每个搜索词按顺序模糊命中 `matches`。所有条件按 AND 组合，返回新切片且不改变原顺序。
- **搜索与命中位置。** `SearchWords` 拆分搜索词，`SearchMode.Matches` 要求每个词至少命中一个字段。`Hits` 只为要绘制的字段计算字符位置，与过滤共用 `match`，不解释终端转义、截断和编号。
  - `CatalogSearch` 供 `Filter.Apply`、TUI 目录和命令查询使用，在 ID、名称、分组或单个标签内忽略大小写按顺序匹配。命令查询可能直接选择唯一候选；自动化应传完整 ID。
  - `PickerSearch` 在已给定的候选中按连续子串查找，包含名称、分组、标签、API、context、用户和命名空间，排除隐藏 ID。全屏与编号菜单共享此规则。命名空间选择器只复用单字段 `MatchText`，不扩展候选范围。改变这两种搜索的范围前须评估直接切换与机器查询兼容性。
- **编辑只改管理信息。** `Edit` 和 `EditBatch` 共用 `applyMetadata`。一次事务内按 ID 复核全部原管理信息，包括预览中未变化的条目。全部通过才在最新记录上设置管理信息，调用一次 `Apply`，不传 `Data`，保留期间更新的摘要和探测结果。
- **批量范围。** `PreviewBatch` 保留选择顺序，仅修改分组和标签。`EditBatch` 拒绝空批次、重复 ID、名称或描述变化以及无效元数据。复核全部条目后只提交有变化的项，没有变化时不调用 `Apply`。
- **过期选择不自动重试。** 条目消失或管理信息在预览后变化时返回错误，要求重新选择或重新编辑。

### 受管文件检查与接管

- **调用方提供库会话。** `Find`、`InspectCurrent`、`Reconcile` 接收 `storage.Transaction` 形状的接口，不自行加锁；锁顺序和事务提交由调用方负责。
- **只读视图不改目录。** `InspectCurrent` 读取当前文件并调用 `kube.InspectManaged`，不比较或更新摘要；配置问题作为调用方数据返回。
- **接管不重写 YAML。** `Reconcile` 发现摘要不一致时，先用 `kube.InspectManaged` 校验当前文件，再以 `storage.Change{Entry: updated, Adopt: true}` 提交。`storage` 会再次确认磁盘摘要与接管值一致。
- **结构失效才失败。** 文件无法解析、context 不匹配或引用失效返回配置错误；错误文案描述配置问题，而不是“外部修改”。只有成功接管才返回 `adopted=true`。
- **接管后整体结论失效。** `Reconcile` 更新 `Entry.Digest` 并将 `Probe.Outcome` 置为未知，保留名称、来源和服务历史；与 `model.Entry.ReplaceConfig` 清空探测历史的语义不同。
- **不改写外部修改。** 外部工具通过全局软链或 `KUBECONFIG` 改写受管文件后，本包以磁盘内容为准；结构有效就接受，不尝试恢复旧内容。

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

### 接管接口

| 接口 | 用途 |
| --- | --- |
| `Find(tx entryLister, id string) (model.Entry, error)` | 列出并查找 ID；条目不存在时返回 `ErrEntryMissing`，与读取失败区分 |
| `InspectCurrent(tx, entry) (kube.Details, string, error)` | 返回同一次读取的详情与文件摘要，不更新目录摘要 |
| `Reconcile(tx reconciler, entry) (model.Entry, kube.Details, bool, error)` | 读取、校验并按需接管摘要；返回更新后的条目、详情和是否接管 |
| `ReconcileContext(ctx, tx, entry)` | 同一接管流程，在发布变更前检查取消；进入 `Apply` 后以事务结果为准 |
| `reconciler`（包内接口） | `ReadCurrent` + `Apply`，由 `storage.Transaction` 满足 |

`Find` 使用 `List` 线性查找，不假设数据库索引；调用方不应把该接口当作通用查询层。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增读模型字段 | 从 `kube.Details` 或条目派生；同步 CLI/TUI 的字段选择，不在本包写文案 |
| 改状态或筛选 | 保持“配置问题优先于历史探测”；同步 `ls` 的 `--group`/`--tag`/`--namespace`/`--context`/`--status` 契约和测试 |
| 改候选规则 | 说明 ID、同名、模糊匹配的优先级；不能把歧义静默选第一条 |
| 改编辑写入 | 保持元数据校验和提交前一致性检查；需要改凭据时另走导入或刷新路径 |
| 新增批量读取 | 尽量在同一个库事务内完成，避免列表各条目看到不同快照 |
| 新增搜索字段 | 明确它属于 `ls` 过滤还是交互选择器；两处语义不同，不能只改一处 |
| 改变受管校验 | 改 `kube.InspectManaged`，不要在两处复制单 context 规则 |
| 改变接管条件 | 同步 `storage` 的 `Adopt` 校验和本页；说明旧摘要、探测历史和失败路径 |
| 新增读取方 | 只依赖所需接口；只读视图用 `InspectCurrent`，会写入或切换的路径用 `Reconcile` |
| 新增错误分类 | 保持“配置问题”与“外部修改”可区分，不把凭据或正文带进错误 |

## 验证

- `go test ./internal/environment -count=1`
- 覆盖：空库、配置问题与历史探测并存、同名候选、ID 精确匹配、分组/标签/命名空间/context/状态筛选、编辑无变化、编辑后条目消失或元数据变化
- 60/80/120 列的显示断言在 `internal/commands/ls` 和 `internal/cli/selector` 的布局测试中验证，不在本包重复
- `go test ./internal/storage -run Adopt -count=1`
- 覆盖结构有效的外部修改、损坏文件、context 不匹配、接管摘要与磁盘不一致
- 跨包路径在 `internal/activation`、`internal/environment`、`internal/probe` 和 `internal/importing` 的测试中验证

## 相关文档

- [架构设计：命令归属](../../architecture.md#命令归属)
- [架构设计：用例与界面](../../architecture.md#用例与界面)
- [环境模型](model.md)
- [`internal/storage`](storage.md)
- [`internal/kube`](kube.md)
- [`internal/commands`](commands.md)
