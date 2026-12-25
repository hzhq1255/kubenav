# `internal/library`

> 核对基准：2026-12-25 / 工作区库内职责

[源码](../../../internal/library) · [模块索引](../README.md) · [`path`](path.md)

`kswitch.db` 使用 `modernc.org/sqlite` 单连接。活动库 v1、v2 在库锁内先恢复事务。v2 仍有活跃会话时拒绝升级。通过 `MigrationBackup` 生成并回读迁前 v1 归档，复核文件后在同一事务中依次升级到 v3。旧记录的 `probe_success` 为 NULL，失败和通过分别为 0、1。

逻辑快照不复制数据库页面或会话。`SnapshotLegacy` 不含整体结论，拒绝有损导出；`SnapshotProbe` 包含整体结论。快照 v2 不含会话表，与旧活动库 v2 分别校验。恢复在私有暂存区校验、升级并封存。

`WithCopies` 在锁内处理 `sessions`。先登记私有目录、文件及暂存文件的设备号和 inode，再写凭据。`ReadCopy` 用改名前后文件身份确定来源，摘要变化交给用例校验。`CloseCopy` 允许重试，保留未知文件；只有等待者和直接子进程均已退出才回收残留。用启动时间区分 PID 复用，无法取得时保守判断。`LookupEntries` 用已有共享锁只读定位。

配置库的持久化层：活动库布局、SQLite 目录、私有受管 YAML、库锁、摘要校验和跨资源事务恢复都由本包独占。

## 职责

`store.go` 管理库入口、锁和会话打开；`schema.go` 定义并校验活动库及快照布局；`records.go` 读写目录行；`files.go` 校验私有文件与目录；`snapshot.go` 读写快照。`transaction.go` 仍协调 YAML 和 SQLite 的提交与恢复，记录写入复用它传入的事务。

| 负责 | 不负责 |
| --- | --- |
| 打开和初始化库根目录、校验权限与布局 | 解析命令参数、选择条目、渲染界面 |
| 读写 `kswitch.db`（Schema v3，STRICT 表） | 判断业务冲突、决定预览内容 |
| 读写信封文件 `configs/<id>.yaml`（`0600`） | 生成 kubeconfig 内容或探测集群 |
| 库锁、事务清单和中断后的回滚/完成 | 归档格式与归档成员（属于 `internal/backup`） |
| 摘要计算与校验、快照清单 | 探测协议、命名空间规则（属于 `internal/kube`） |
| 恢复暂存布局和空库发布/原地事务 | 确认恢复、展示依赖统计或退出码 |

本包不产生界面数据。列表、详情、导入和恢复预览由用例包从 `catalog.Entry`、YAML 内容和快照信息构造；`internal/terminal` 只负责排版。

## 布局

```
<root>/                        # 真实目录，模式 0700
├── kswitch.db                 # 目录记录；不含凭据正文
├── configs/<id>.yaml          # 受管 kubeconfig，模式 0600
├── config.json                # 语言偏好；仅当库根就是默认配置目录时存在，不属于整库快照
├── .transaction/              # 进行中的文件事务清单与暂存文件
└── .transaction-retired/      # 已完成事务的退役清单
```

根目录默认 `~/.config/kswitch`（XDG 感知），`KUBENAV_HOME` 覆盖，未设置时回退 `KSWITCH_HOME`。根必须是真实目录而非软链，且模式为 `0700`；父目录存在时，缺失的根会以 `0700` 创建。语言偏好始终读默认配置目录（或 `XDG_CONFIG_HOME/kswitch`）的 `config.json`，不随 `KUBENAV_HOME` 移动。

## 边界与不变量

- **身份只用 ID。** 名称、context 名和 API 地址都可能重名或被修改，不能作为唯一键。`Path` 和 `IDForPath` 只接受 32 位小写十六进制 ID。
- **SQLite 不存凭据正文。** 目录只保存 `id`、`digest`、`context`、管理信息、来源和探测历史；YAML 正文只在 `configs/`。
- **摘要是内容指纹。** `Digest` 为 SHA-256 小写十六进制；写入时必须与 `Change.Entry.Digest` 一致，单文件上限 16 MiB。
- **纯元数据写入不改摘要。** `Change{Entry}` 不含 `Data` 时，条目摘要必须与库内一致；否则拒绝。
- **刷新独立核对两份摘要。** `NewRefreshChange` 将已有 ID、目录旧摘要和已校验的磁盘摘要绑定到替换操作，禁止用来新增、删除或只改元数据。回滚原件对应磁盘实际摘要，目录由 SQLite 回滚。普通写入的摘要条件不变。
- **接管不重写 YAML。** `Change.Adopt` 保存调用方提供的目录记录；若新摘要与库内不同，写入前必须确认磁盘当前文件的摘要等于接管值，避免记录写了一半的内容。`Apply` 拒绝同时带 `Data` 和 `Adopt`。
- **修复先保留原件。** `PrepareRepair` 返回目录记录、原件实际摘要、预定救援路径和供用例校验的原件字节。此时不创建副本。`Repair` 在库锁内复核原记录和实际摘要，在私有 `backups/` 目录写入 `0600` 暂存文件，落盘并回读核对摘要后以硬链接独占发布，成功后才暂存替换。事务按实际旧摘要恢复；已验证的副本独立保留，不是整库归档。
- **损坏的 v1、v2 库可先修复。** 只有上述两个入口在原版本内校验结构、恢复事务并处理指定条目，不升级版本。下次普通打开仍须完成迁移备份；其他条目仍损坏时迁移仍会失败。
- **跨资源写入走同一事务。** SQLite 与文件变更通过事务清单协调；中断后依据 SQLite 中的事务标识判断回滚或继续，无法判断时保留日志、不继续写库。
- **锁顺序固定。** 同时需要全局默认锁和库锁时，先取全局默认锁；库锁只协调 KubeNav 进程，不覆盖外部编辑器。`WithLock` 可在不打开数据库时与库目录发布互斥。
- **不绕过本包改写受管文件。** [`managed.Reconcile`](../managed/README.md) 校验合法外改后，更新摘要并将探测整体结论重置为未知，通过 `Change.Adopt` 提交。结构失效时拒绝接管。
- **恢复只接受空目标。** 预检只读打开数据库，确认后在锁内重新检查，再升级并写入。保留 `config.json` 和已有库的 `0700` 真实 `backups/` 目录。目标已有条目或非预期文件时拒绝。
- **摘要在锁内复核。** 暂存旧文件前验证旧摘要，安装时要求磁盘内容等于事务旧状态或新状态；两者都不是时拒绝继续。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Store`、`New(root)` | 解析并校验库根；`Path`、`RootPath`、`IDForPath` 提供路径映射 |
| `Store.With`、`InTransaction` | 在库锁内打开会话并执行回调；会话关闭后不可复用 |
| `Store.WithLock` | 只持库锁、不打开数据库，供目录发布等互斥操作 |
| `Transaction` | 事务内 `List`、`Read`（校验摘要）、`ReadCurrent`（不校验摘要）、`Apply` |
| `Change` | 条目变更；`Data` 写 YAML，`Delete` 删除，`Adopt` 保存目录记录而不重写 YAML |
| `SnapshotReader`、`Store.WithSnapshot` | 同一会话内读取快照清单、SQLite 快照和 YAML，供备份使用 |
| `RestoreStage`、`Store.NewRestoreStage` | 私有暂存目录；调用方解包校验、`Seal` 后 `Install` |
| `CheckRestoreTarget` | 按空库规则检查目标，不写入 |
| `ReadSnapshot` | 只读校验 SQLite 快照的格式、完整性和事务标识 |
| `Digest`、`NewID` | SHA-256 摘要与随机 32 位十六进制 ID |

`ReadCurrent` 供受管状态检查、接管及修复预览使用；普通读取必须用 `Read`，它会在返回前核对摘要。调用方只依赖所需能力，不传数据库会话或 `Store` 给业务模块。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增目录字段 | 同时更新 schema、`entryColumns`、扫描、写入和严格 schema 校验；旧库要能打开，必要时先定义迁移 |
| 调整写入顺序 | 说明中断后如何判定回滚或完成，以及重试会看到什么；补 `store_test.go` 的故障注入用例 |
| 修改接管 | 保持“先校验结构、后比较磁盘摘要、只更新目录”的顺序；同步 `managed`、`activation` 和 `adopt_test.go` |
| 新增文件类型 | 明确权限、大小上限和摘要规则；不要放进 `configs/` 之外的可执行路径 |
| 修改锁或恢复 | 用旧版遗留的中断状态验证两个方向；同版本自测不能替代旧样例 |
| 修改恢复发布 | 保持空目标复核、偏好文件保留和锁内重判；同步 `internal/backup` 与 `transfer` 的预览语义 |

## 验证

- `go test ./internal/library -count=1`
- 涉及并发、锁或恢复时补 `go test -race ./internal/library`
- 覆盖：旧库打开、schema 不符、摘要不匹配、纯元数据改摘要、接管摘要与磁盘不一致、事务中断两侧、恢复目标非空/含偏好文件、快照完整性
- 旧库、旧备份和中断状态用固定样例验证，见[编码规则：验证](../../coding-rules.md#验证)

## 相关文档

- [架构设计：配置库与外部文件](../../architecture.md#配置库与外部文件)
- [架构设计：兼容契约](../../architecture.md#兼容契约)
- [`internal/managed`](../managed/README.md)
- [`internal/backup`](../backup/README.md)
- [`internal/commands/transfer`](../commands/transfer/README.md)
