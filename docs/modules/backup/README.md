# `internal/backup`

> 核对基准：2026-12-24 / 0.5.0 V05

[源码](../../../internal/backup) · [模块索引](../README.md)

`MigrationBackup` 接收已锁定的快照读取能力，复用 v1 创建和恢复校验，不再获取库锁。验证通过后由 `library` 提交活动库升级。

版本化整库归档格式、成员校验和恢复前解包。定义 v1、v2 归档成员与限额，消费库快照并准备私有暂存内容；不决定活动库布局或发布方式。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 定义 v1、v2 归档成员名、清单和校验和 | 打开活动库、取得库锁或发布恢复结果 |
| 通过快照接口读取同一时点的 SQLite 与受管 YAML | 选择条目、确认恢复或渲染预览 |
| 原子创建备份文件，拒绝覆盖已有输出 | 管理 `configs/` 布局或条目 ID |
| 解包到调用方提供的私有暂存区并逐项校验 | 信任归档中的路径、权限或大小 |

## 边界与不变量

- **v1、v2 共用成员名。** `manifest.json`、`kswitch.db`、`configs/<32 位小写十六进制>.yaml`；不随活动库布局文件名变化。
- **清单先行。** 第一个成员必须是清单，`version` 为 `1` 或 `2`；清单含每个成员的路径、大小和 SHA-256。未知字段、重复路径、缺失数据库或非法路径都拒绝。
- **限额明确。** 清单 ≤ 4 MiB，整包内容 ≤ 512 MiB，单个配置文件 ≤ 16 MiB，成员大小必须大于 0。
- **归档含凭据且未加密。** 输出文件以 `0600` 创建；文档和界面只能说明“私有、未加密”，不能写成已加密。
- **创建不覆盖。** 只解析已有父目录的软链，保留末级文件名，末级软链也视为已存在。先在实际输出目录的私有临时目录写完整归档，再硬链接到目标；目标在初检后出现时失败且不覆盖。成功后同步目标目录。
- **恢复只解包和校验。** `PrepareRestore` 不检查目标库，也不发布；它要求输入是常规文件且组/其他用户无权限，校验 gzip 单流、无尾随数据、成员完整性和 SQLite 快照。
- **不信任归档路径。** 成员名先经清单白名单校验，再把 ID 交给 `RestoreDestination.ConfigPath` 映射到实际布局，不直接拼接输出路径。
- **依赖统计是预览数据。** `Preview{Count, Dependencies}` 只含数量和依赖分类计数，不含凭据或 kubeconfig 正文。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Archive`、`New` | `Create(SnapshotSource, output)` 和 `PrepareRestore(input, RestoreDestination)` |
| `SnapshotSource` | `WithSnapshot(func(library.SnapshotReader) error)`；由 `library.Store` 满足 |
| `RestoreDestination` | 暂存区路径、读取条目和 `Seal`；由 `library.RestoreStage` 满足 |
| `Preview` | 恢复数量和各依赖出现次数 |

普通备份写入 `version: 2`，对应 `library.SnapshotProbe`，包含最近一次探测的整体结论。迁移备份仅写入和回读 `version: 1`，对应 `library.SnapshotLegacy`。恢复按清单选择快照格式，拒绝未知版本和格式错配。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 升级归档格式 | 定义版本判定、旧版读取方向和回退方式；保留 v1 成员名或明确不兼容 |
| 新增成员 | 同步清单校验、大小上限、路径白名单和恢复映射；默认拒绝未知成员 |
| 调整创建顺序 | 说明中断后目标是否可见、是否可能覆盖，以及目录同步点 |
| 调整恢复校验 | 保持“先解包校验、后由目标库复核”的顺序，不提前改活动库 |
| 新增依赖分类 | 只影响 `Preview`，不改变归档内容或 kubeconfig |

## 验证

- `go test ./internal/backup -count=1`
- 覆盖：重复/缺失/多余成员、错误大小与校验和、尾随 gzip 数据、非私有输入、非空目标之外的格式错误、旧 v1 固定样例
- 与 `internal/library` 的恢复协作在 `internal/commands/transfer` 和 `internal/library` 测试中验证

## 相关文档

- [架构设计：配置库与外部文件](../../architecture.md#配置库与外部文件)
- [架构设计：兼容契约](../../architecture.md#兼容契约)
- [`internal/library`](../library/README.md)
- [`internal/commands/transfer`](../commands/transfer/README.md)
- [`internal/localfs`](../localfs/README.md)
