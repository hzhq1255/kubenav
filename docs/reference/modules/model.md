# `internal/environment/model`

> 核对基准：2026-12-28 / 0.6.0 B2 环境模型与目录

受管条目的唯一实体定义。模型只依赖标准库，调用方提供已校验的摘要、元数据和探测结果。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 定义 `Entry`、`Metadata`、`Source`、`Probe` 及校验规则 | 读写 SQLite、受管 YAML 或锁 |
| 定义 ID 与摘要的格式约束 | 生成 ID 或计算 SHA-256（分别属于 `storage`） |

## 边界与不变量

- **身份只用 ID。** `Entry.ID` 为 32 位小写十六进制，`Digest` 为 64 位小写十六进制；名称、context 和 API 地址都不能替代。
- **目录记录可校验。** `Entry.Validate` 要求 context 和 name 非空，文本为合法 UTF-8 且不含 NUL，探测时间的 UTC 年份在 `0–9999` 之间。纯空白的旧名称仍可通过条目校验；新增或编辑走更严格的 `Metadata.Validate`（`TrimSpace` 后不能为空）。
- **摘要代表凭据正文。** 本包只校验摘要格式；摘要与 YAML 的一致性由 `storage` 写入时核对。
- `Probe.Outcome` 区分未知、失败和通过，旧条目不根据服务状态猜测认证结果。
- **替换配置会清空探测历史。** `ReplaceConfig` 更新摘要并把 `Probe` 置零；仅改管理信息不影响摘要和探测历史。
- **接管外部修改保留服务历史。** `AdoptConfig` 更新摘要并将整体结论重置为未知，保留探测时间、状态和版本。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Entry` | 目录记录：ID、摘要、context、管理信息、来源和历史探测 |
| `Metadata` | 名称、分组、描述和标签；`Validate`、`Entry.Metadata`、`SetMetadata`、`SameMetadata` |
| `Source`、`Probe` | 导入来源标识与上次探测结果（状态、版本、时间） |
| `Entry.Validate`、`ValidID`、`ValidDigest` | 结构校验；调用方在读取边界使用 |

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增条目字段 | 同步 `storage` 的 schema、扫描和写入，并定义旧库读取方式；不要让包直接访问数据库 |
| 放宽校验 | 先确认旧库样例仍可读取，并说明新写入的拒绝边界 |

## 验证

- `go test ./internal/environment/model -count=1`
- `TestProbeOutcomeLifecycle` 对照编辑、接管和正式替换三条路径。

## 相关文档

- [目录与接管](environment.md)
- [持久化](storage.md)
