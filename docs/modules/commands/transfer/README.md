# `internal/commands/transfer`

> 核对基准：2026-12-24 / 0.5.0 V05

[源码](../../../../internal/commands/transfer) · [模块索引](../../README.md) · [`backup`](backup.md) · [`restore`](restore.md)

显式 `--to` 目标与默认库使用相同的迁移备份能力；归档输入由 `backup` 按 v1 或 v2 验证，恢复后的活动库使用 v3。

整库备份和恢复的用例编排：先接管有意外的当前文件，再生成归档；恢复先解包校验、检查目标，再在锁内重新判断并发布。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 把用户路径展开为绝对路径 | 定义归档成员、校验和或版本（属于 `internal/backup`） |
| 备份前逐条接管结构有效的外部修改 | 决定活动库布局或直接写 SQLite/YAML |
| 创建私有恢复暂存区并解包校验 | 渲染预览、确认或退出码 |
| 确认前检查目标库是否为空 | 在确认期间持有库锁 |
| 发布时在库锁内重新检查目标并安装 | 接管全局默认或修改 `KUBECONFIG` |

## 边界与不变量

- **备份前统一快照语义。** `Backup` 先在一个库事务内对所有条目执行 `managed.Reconcile`；任何条目结构失效都让备份失败，避免“一个外部修改导致整库不可备份”。随后用 `SnapshotSource` 在同一时点读取目录和 YAML。
- **输出不覆盖。** 本包只展开路径并调用归档创建；同名输出拒绝、临时文件和硬链接发布由 `internal/backup` 负责。
- **恢复先校验后询问。** `Restore` 创建私有暂存区，`PrepareRestore` 解包并校验清单、校验和、SQLite 快照及每个受管 kubeconfig；成功后调用 `CheckRestoreTarget`。归档损坏不会进入确认。
- **确认不持锁。** `confirm` 回调只接收 `RestorePreview{Target, Count, Dependencies}`；在用户确认期间不持有库锁，确认后 `Install` 重新检查目标。
- **只接受空目标。** 目标非空时在确认前阻断；提交时再次检查，目标在确认期间出现内容则失败。目标库中单独的偏好文件 `config.json` 由 `library` 保留，不计入非空判定。
- **不切换作用域。** 备份不含语言偏好；恢复不修改全局默认、当前 shell 或 `KUBECONFIG`。探测记录随快照恢复，但只是历史。
- **失败仍给出目标。** 暂存区创建、校验或安装失败时返回目标库根路径，便于界面说明失败位置；临时暂存目录由 `Close` 清理。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Transfer`、`Backup`、`Restore`、`New(home, store)` | 备份与恢复用例 |
| `Backup(path) (string, error)` | 返回展开后的输出路径 |
| `Restore(path, root, confirm) (string, error)` | 可选目标库；返回目标根路径 |
| `RestorePreview` | `Target`、条目 `Count` 和依赖计数；确认所需的结构化数据 |
| `recoveryStore`（包内接口） | 快照读取、事务、目标检查和恢复暂存 |

`RestorePreview` 不包含凭据、kubeconfig 正文或条目列表；需要逐条说明时由归档层和预览层另行提供。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 改备份前处理 | 保持“先接管、后快照”；不要在归档过程中写回受管文件 |
| 改恢复确认 | 预览数据保持结构化；确认回调不得获得并修改库内状态 |
| 改目标检查 | 提交时必须在库锁内重新判断，不能依赖确认前的结论 |
| 支持新归档版本 | 用例接口保持不变，版本判定放在 `internal/backup` |
| 新增依赖提示 | 只影响 `RestorePreview.Dependencies`，不改变恢复内容 |

## 验证

- `go test ./internal/commands/transfer -count=1`
- 覆盖：外部修改后仍可备份、输出已存在、归档损坏、目标非空、确认期间目标变化、目标含偏好文件、取消确认
- 与归档格式相关的边界在 `internal/backup` 测试中验证；与目标库布局相关的边界在 `internal/library` 测试中验证

## 相关文档

- [架构设计：配置库与外部文件](../../../architecture.md#配置库与外部文件)
- [架构设计：用例与界面](../../../architecture.md#用例与界面)
- [`internal/backup`](../../backup/README.md)
- [`internal/library`](../../library/README.md)
- [`internal/managed`](../../managed/README.md)
