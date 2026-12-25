# 0.6.0 领域与接入层迁移任务

[方案](plan.md) · [路线图](../../../docs/roadmap.md) · [验证规范](../../../docs/testing.md)

当前阶段：A，已完成首轮静态盘点。依据为 `fix/0.5.2-architecture-governance` 工作区（HEAD `8452ee9`，含未提交改动）。目标版本 `0.6.0`。计划以上一正式补丁 `v0.5.2` 为发布对照，实际 SHA 待固定。原工作区结果仅供规划。

## 版本交接与需求追踪

先完成[安全补丁提取](../2026-12-25-architecture-governance/plan.md#提取与放行顺序)。保留 G01–G03 的行为和回归测试。下表是原混合工作区与新版本的对应关系，同一原编号可涉及多个验收项。

| 交付项 | 复用的已有工作 | 实施与复核 |
| --- | --- | --- |
| V01 环境模型 | `catalog`、`managed` 调用链盘点 | A4、B2 |
| V02 激活与会话 | G07 生效配置、默认入口拆分 | B3、D3 |
| V03 接入与修复 | G04 提交结果和 CLI/TUI 调用方一起迁入 | B4、D2 |
| V04 探测与备份 | G06 探测错误分类 | B5、B6、D2 |
| V05 存储与连接 | `library` 包内整理、G05 共享客户端 | B1、B3、B5 |
| V06 命令适配 | G06 会话窄接口、终端职责整理 | D1–D3 |
| V07 全屏与选择器 | G06 对话框与任务、G08 布局、视觉基线与对应更新日志 | C1、D3 |
| V08 机器协议 | G06 `terminal/protocol` 与四个 Schema 对照 | A4、D1、D2 |
| V09 共享能力与治理 | G06 `locale`、`render`，G09 知识库与门禁 | A3、C1、E1，全程同步 |

- [ ] 确认补丁基线已包含三项修复，按批次核对重叠文件，特别是生效配置、预览保护和本地化文案。禁止直接用旧工作区覆盖补丁。
- [ ] 为每项记录已复用的提交、仍需实现的部分及本版验收证据。选择器视觉变化与原补丁输出分开比较，补丁中的安全回归必须继续通过。

## A · 先确定哪些状态必须一起更新

- [x] A1 从 [wiring.go](../../../internal/terminal/wiring.go) 追踪入口、共享用例、写入与失败路径，列出下表。
- [x] A2 识别同名路径、存储依赖和质量检查中的路径约束，给出首轮迁移顺序。
- [ ] A3 实施前固定干净的基线 SHA、旧二进制、临时 HOME 与合成库；记录机器输出、交互、覆盖率和存储性能基线。核对每个领域的文件清单，跨包按实际归属合计，避免重复计数。
- [ ] A4 复核下表与依赖图，给每条失败路径绑定现有用例或补测任务。确认锁顺序、失败后状态和回退方式后再进入 B。

| 调用路径 | 业务判断与写入边界 | 必须验证的失败路径 |
| --- | --- | --- |
| `ls/show/edit`、TUI 目录 | [目录读取](../../../internal/commands/directory/catalog.go)检查配置；[编辑](../../../internal/commands/directory/edit.go)在事务中复核后批量提交 | 查询不触发接管；批量编辑中任一目标过期，整批不写 |
| `use/current/ns`、`shell/run` | [生效配置](../../../internal/commands/activation/effective.go)识别来源，[会话](../../../internal/commands/activation/session.go)协调副本，存储管理租约 | 候选与提交的摘要不一致时拒绝切换；启动或关联失败清理本次副本 |
| `rm`、TUI 删除 | [删除计划](../../../internal/commands/activation/remove.go)在默认锁、库事务内按顺序复核身份、摘要、引用和默认指向 | 确认后新增副本或目标变为全局默认时拒绝删除，保留原件 |
| `import/repair`、TUI 刷新 | [导入计划](../../../internal/commands/importconfig/plan.go)重算决策；[刷新](../../../internal/commands/importconfig/refresh.go)先取默认锁再取库锁；修复由存储保全原件 | 来源读取或预览失败不提交；过期计划不能覆盖外改；事务报错不返回成功 ID |
| `probe`、TUI 批量探测 | [探测用例](../../../internal/commands/probe/probe.go)在库锁外请求，保存前复核摘要；[批次循环](../../../internal/terminal/probe.go)目前位于终端 | 请求取消不虚构响应；完成后保存失败保留响应，旧结果不覆盖新配置 |
| `backup/restore`、TUI 恢复 | [编排](../../../internal/commands/transfer/transfer.go)调用[归档实现](../../../internal/backup/archive.go)，存储负责快照与恢复发布 | 取消或目标库变化时不覆盖；旧快照仍可读；恢复保留用户偏好 |

### 首轮依赖决策

1. `catalog` 暂留纯模型。`storage` 只引用模型，`environment` 可消费模型和受管读取接口。禁止把依赖存储的 `managed` 整体并入存储所引用的模型包。首轮保留 `managed` 的读写协调，后续依据调用方决定去留。
2. `activation` 暂留删除协调与会话，不为目录对称拆开默认锁与库事务。`importing` 通过已有默认引用接口协作。`probe` 通过生效配置读取接口获取当前环境。
3. 先迁出现有 `commands/probe`，再创建同名 CLI 包。`commands/transfer` 合入现有 `backup` 时先核对接口与构造函数重名。迁移期间每个入口只注册一次。
4. `commands` 顶层只保留根入口与真实子命令。A4 需列出 CLI 专用 Schema、输出与选择器的调用方，明确共享代码位置。禁止新增占位目录、复制协议类型或让子命令回引根包。

## B–E · 实施顺序与验收

各行可单独验证和回退。只有实际完成并附上对应提交、检查结果和剩余风险后才勾选。

| 状态 | 任务 | 前置 | 验收重点 |
| --- | --- | --- | --- |
| [ ] | B1 将 `library` 整体更名为 `storage`，不改事务算法与磁盘路径 | A4 | 同步 [SQL 依赖门禁](../../skills/architecture-review/scripts/check_boundaries.py)、[覆盖率统计](../../../tests/coverage.py)、[性能测试](../../../tests/benchmark.py)及其测试夹具；确认存储覆盖率分母非零，旧库、锁、快照与故障恢复通过 |
| [ ] | B2 将目录查询、编辑迁入 `environment`，明确状态转换 | B1 | 普通检查只读；外改接管保留历史并重置结论；正式替换清空历史；无循环依赖 |
| [ ] | B3 迁出 `activation`，保留会话与命名空间 | B2 | `TestNamespaceRejectsMixedSnapshot`、`TestRemovalRechecksSessionCountAndIdentity`、`namespace-switch`、`session-failures` |
| [ ] | B4 迁出 `importing`，归拢去重和刷新决策 | B3 | 新增、跳过、刷新、修复与假 SSH 取消；`TestImportResultRequiresSuccessfulTransaction` |
| [ ] | B5 迁出 `probe`，将批次执行与取消规则移出终端 | B3 | CLI/TUI 同一批次的结果顺序、部分结果和取消语义一致；`probe-loopback` |
| [ ] | B6 将 `transfer` 合入 `backup`，保留归档兼容 | B2 | `TestSnapshotFormatsAndRestore`、`TestBackupWaitsForConcurrentRefresh`、`backup-restore` |
| [ ] | C1 迁移确有共享需求的技术能力，独立 `internal/tui` | B4–B6 | 移除 `terminalUI.backend app` 依赖；焦点、确认、取消、SSH 交接、非 TTY 与 Race 通过 |
| [ ] | D1 用 `ls/show` 试点根注册与最小子命令结构 | C1 | 每个命令默认只含 `command.go` 和测试；帮助、筛选、表格、Schema、JSON/YAML 对照通过 |
| [ ] | D2 迁移 `path/current`，再迁 `edit/rm/import/repair/probe/backup/restore` | D1 | 路径与提示符逐字节对照；预览写失败、拒绝、过期、脱敏和退出码回归通过 |
| [ ] | D3 迁移 `use/ns/shell/run/tui` 及默认入口 | D2 | 裸命令、选择器、进程标准流、信号、会话、真实 zsh、补全及命令元数据通过 |
| [ ] | E1 核对调用方并移除旧 `terminal` 根包 | D3 | 无旧入口或遗留依赖；逐包文档和视觉基线归位；完整候选重新评审与验证 |

## 每批收口

- 记录基线与候选、变更包、调用方、失败后状态及证据路径。开发中运行 `python3 .agents/skills/architecture-governance/scripts/scope.py --worktree`，按[职责复审阈值](../../../docs/release.md#职责复审阈值)复核新增及存量命中。
- 同批调整依赖门禁和反例、文档映射及工程脚本。执行 `make check` 和受影响测试；写入、交互、兼容变化按[方案](plan.md#分批实施与验收)追加检查。禁止把旧包测试因路径变化未执行计作通过。
- 回退时一起撤回该批实现、调用方、门禁和文档。若下游已迁移，按依赖逆序回退，不操作用户库。最终按整版差异评估，不按单批规模放行。
