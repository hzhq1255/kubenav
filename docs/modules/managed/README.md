# `internal/managed`

> 核对基准：2026-12-24 / 0.5.0 V05

[源码](../../../internal/managed) · [模块索引](../README.md)

按 ID 读取受管条目、核对磁盘上的受管 YAML，并在结构有效时接管摘要。列表、详情、切换、探测、导入、备份和删除共用这一套读取规则。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 从库会话中按 ID 找到条目（`Find`） | 选择条目、解析命令行或渲染详情 |
| 读取磁盘当前文件并校验单 context、引用和 context 对应关系 | 打开库锁、开启事务或写受管 YAML |
| 摘要不一致但结构有效时，把目录摘要更新为当前内容 | 决定预览内容、确认或退出码 |
| 区分“配置已损坏”和“外部修改”两类错误 | 计算备份归档或恢复布局 |

## 边界与不变量

- **调用方提供库会话。** `Find`、`InspectCurrent`、`Reconcile` 接收 `library.Transaction` 形状的接口，不自行加锁；锁顺序和事务提交由调用方负责。
- **只读视图不改目录。** `InspectCurrent` 读取当前文件并调用 `kube.InspectManaged`，不比较或更新摘要；配置问题作为调用方数据返回。
- **接管不重写 YAML。** `Reconcile` 发现摘要不一致时，先用 `kube.InspectManaged` 校验当前文件，再以 `library.Change{Entry: updated, Adopt: true}` 提交。`library` 会再次确认磁盘摘要与接管值一致。
- **结构失效才失败。** 文件无法解析、context 不匹配或引用失效返回配置错误；错误文案描述配置问题，而不是“外部修改”。只有成功接管才返回 `adopted=true`。
- **接管后整体结论失效。** `Reconcile` 更新 `Entry.Digest` 并将 `Probe.Outcome` 置为未知，保留名称、来源和服务历史；与 `catalog.Entry.ReplaceConfig` 清空探测历史的语义不同。
- **不改写外部修改。** 外部工具通过全局软链或 `KUBECONFIG` 改写受管文件后，本包以磁盘内容为准；结构有效就接受，不尝试恢复旧内容。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Find(tx entryLister, id string) (catalog.Entry, error)` | 列出并查找 ID；条目不存在时返回 `ErrEntryMissing`，与读取失败区分 |
| `InspectCurrent(tx, entry) (kube.Details, string, error)` | 返回同一次读取的详情与文件摘要，不更新目录摘要 |
| `Reconcile(tx reconciler, entry) (catalog.Entry, kube.Details, bool, error)` | 读取、校验并按需接管摘要；返回更新后的条目、详情和是否接管 |
| `ReconcileContext(ctx, tx, entry)` | 同一接管流程，在发布变更前检查取消；进入 `Apply` 后以事务结果为准 |
| `reconciler`（包内接口） | `ReadCurrent` + `Apply`，由 `library.Transaction` 满足 |

`Find` 使用 `List` 线性查找，不假设数据库索引；调用方不应把该接口当作通用查询层。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 改变受管校验 | 改 `kube.InspectManaged`，不要在两处复制单 context 规则 |
| 改变接管条件 | 同步 `library` 的 `Adopt` 校验和本页；说明旧摘要、探测历史和失败路径 |
| 新增读取方 | 只依赖所需接口；只读视图用 `InspectCurrent`，会写入或切换的路径用 `Reconcile` |
| 新增错误分类 | 保持“配置问题”与“外部修改”可区分，不把凭据或正文带进错误 |

## 验证

- `go test ./internal/managed -count=1`
- `go test ./internal/library -run Adopt -count=1`
- 覆盖结构有效的外部修改、损坏文件、context 不匹配、接管摘要与磁盘不一致
- 跨包路径在 `internal/commands/activation`、`internal/commands/directory`、`internal/commands/probe` 和 `internal/commands/importconfig` 的测试中验证

## 相关文档

- [架构设计：配置库与外部文件](../../architecture.md#配置库与外部文件)
- [架构设计：用例与界面](../../architecture.md#用例与界面)
- [`internal/library`](../library/README.md)
- [`internal/kube`](../kube/README.md)
- [`internal/commands/directory`](../commands/directory/README.md)
