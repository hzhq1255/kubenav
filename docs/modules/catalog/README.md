# `internal/catalog`

> 核对基准：2026-12-24 / 0.5.0 V05

[源码](../../../internal/catalog) · [模块索引](../README.md) · [`path` 契约](../library/path.md)

`ExactID` 按完整 ID、唯一精确名称的顺序匹配。`run`、指定目标的 `path` 和机器模式 `show` 复用此规则，不执行交互式模糊选择。

受管条目、来源、搜索和导入冲突判定。纯数据与纯规则，不依赖 kubeconfig 解析、存储、网络或界面。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 定义 `Entry`、`Metadata`、`Source`、`Probe` 及校验规则 | 读写 SQLite、受管 YAML 或锁 |
| 判断搜索词是否命中条目 | 解析 kubeconfig、读取凭据、探测集群 |
| 规划导入动作（新增、跳过、刷新、不变）与原因 | 预览排版、确认、退出码或本地化 |
| 定义 ID 与摘要的格式约束 | 生成 ID 或计算 SHA-256（分别属于 `library`） |

## 边界与不变量

- **身份只用 ID。** `Entry.ID` 为 32 位小写十六进制，`Digest` 为 64 位小写十六进制；名称、context 和 API 地址都不能替代。
- **目录记录可校验。** `Entry.Validate` 要求 context 和 name 非空，文本为合法 UTF-8 且不含 NUL，探测时间的 UTC 年份在 `0–9999` 之间。纯空白的旧名称仍可通过条目校验；新增或编辑走更严格的 `Metadata.Validate`（`TrimSpace` 后不能为空）。
- **摘要代表凭据正文。** 本包只校验摘要格式；摘要与 YAML 的一致性由 `library` 写入时核对。
- `Probe.Outcome` 区分未知、失败和通过，旧条目不根据服务状态猜测认证结果。
- **替换配置会清空探测历史。** `ReplaceConfig` 更新摘要并把 `Probe` 置零；仅改管理信息不影响摘要和探测历史。
- **搜索是可预测的子序列匹配。** `Entry.Matches` 把每个搜索词在 `ID`、`Name`、`Group` 和 `Tags` 中做忽略大小写的顺序子序列匹配；不搜索 `Context`、`Description`、`Server` 或 `Source`。交互选择器展示的额外可搜索列属于终端层，不是本规则。
- **导入规划与查询顺序无关。** `PlanImport` 先按 ID 排序已有条目，再按输入顺序给出决策；同批重复摘要归为跳过，同 API 地址只作为预览提示，不参与写入判定。
- 同一 context 优先匹配原始来源 `ExactSource`，没有命中时才考虑等价的旧来源标识。`Source.ImportKey` 忽略重复分隔符、`.` 和绝对路径根部的 `..`，保留其他 `..`。同一匹配键命中多个条目时报错，不按 ID 顺序猜选。目录等价性由来源读取层判断，`catalog` 不访问文件系统。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Entry` | 目录记录：ID、摘要、context、管理信息、来源和历史探测 |
| `Metadata` | 名称、分组、描述和标签；`Validate`、`Entry.Metadata`、`SetMetadata`、`SameMetadata` |
| `Source`、`Probe` | 导入来源标识与上次探测结果（状态、版本、时间） |
| `Entry.Validate`、`ValidID`、`ValidDigest` | 结构校验；调用方在读取边界使用 |
| `Entry.Matches` | `ls`/TUI 文本过滤使用的纯匹配规则 |
| `PlanImport`、`ImportCandidate`、`ImportDecision` | 导入冲突判定；动作与原因由调用方翻译 |
| `ImportAdd`、`ImportSkip`、`ImportRefresh`、`ImportUnchanged` | 动作取值 |
| `ImportNew`、`ImportIdentical`、`ImportSameBatch`、`ImportSameServerInBatch`、`ImportKeepMetadata`、`ImportRequiresRefresh` | 原因取值 |

`ImportDecision` 只带 `ID` 和 `PreviousDigest`，不含凭据或写计划。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增条目字段 | 同步 `library` 的 schema、扫描和写入，并定义旧库读取方式；不要让包直接访问数据库 |
| 新增搜索字段 | 明确它属于 `ls` 过滤还是交互选择器；两处语义不同，不能只改一处 |
| 调整导入优先级 | 补 `import_test.go`，覆盖刷新、相同摘要、同批重复和同 API 地址 |
| 放宽校验 | 先确认旧库样例仍可读取，并说明新写入的拒绝边界 |

## 验证

- `go test ./internal/catalog -count=1`
- 涉及校验或规划调整时补固定样例：旧空白名称、非法十六进制、无效 UTF-8、同批重复摘要
- 与本包相关的跨包行为在 `internal/commands/importconfig`、`internal/library` 和 `internal/terminal` 的测试中验证

## 相关文档

- [架构设计：核心域与模型](../../architecture.md#核心域与模型)
- [架构设计：配置库与外部文件](../../architecture.md#配置库与外部文件)
- [`internal/library`](../library/README.md)
- [`internal/commands/importconfig`](../commands/importconfig/README.md)
- [`internal/commands/directory`](../commands/directory/README.md)
