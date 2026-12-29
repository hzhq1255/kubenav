# 0.6.0 领域与接入层迁移任务

[方案](plan.md) · [路线图](../../../docs/roadmap.md) · [验证规范](../../../docs/testing.md)

正式基线 `v0.5.2`（`d9a8c86`）。[A3/A4 核对记录](baseline.md)包含基线证据、依赖决策和回退约束。B1 的本地验证与提交后复核分开记录，见[评审记录](review.md)。

## 功能保留门禁

**任何一项原有功能丢失、入口不可达、行为意外变化或缺少必要的对照证据，都阻断该批迁移和版本放行。** 修复回归后再继续。不得通过删除测试、放宽断言、跳过平台或修改预期来消除差异。若确需废弃功能或改变兼容契约，暂停相关迁移，单独取得用户确认。

| 对照基线 | 验收对象 | 允许的差异 |
| --- | --- | --- |
| `v0.5.1` | 0.5.2 补丁候选 | 仅 G01–G03 已列明的脱敏与安全拒绝行为；正常操作、选项和自动化接口继续可用 |
| 包含上述修复的正式补丁 | 0.6.0 每批及完整候选 | 保留补丁全部能力与安全回归；对计划内的视觉和定位改进逐项核验 |
| 拆分前快照 `bce6e13` | 0.6.0 交接与最终验收 | 对照 G04–G09，防止提取补丁时遗失尚未发布的改进。快照不能替代正式版本基线 |

以[命令契约](../../../docs/reference/README.md)、[全屏操作表](../../../docs/reference/cli/tui.md)及基线实际行为为依据。A3 从旧二进制导出命令、选项、别名及补全清单，逐项绑定现有测试或补测任务。下表是最低覆盖范围，基线中未列出的能力同样保留。

| 能力 | 必保行为 |
| --- | --- |
| `ls`、`show`、`edit`、`rm`、`path` | 查询筛选、同名消歧、标签和描述、稳定 ID、默认引用保护、路径输出 |
| 裸 `kubenav`、`use`、`current`、`ns` | 搜索选择、全局默认与外部覆盖、会话切换、命名空间候选与直接指定、过期拒绝 |
| `shell`、`run` | 隔离副本、相对引用、参数透传、标准流、信号、退出码和失败清理 |
| `import`、`repair` | 本地、旧版来源与 SSH，多 context 选择、去重、刷新、部分失败、取消、救援原件 |
| `probe`、`backup`、`restore` | 单项与批量、身份与服务状态、取消及历史保存；旧库与归档读取、恢复冲突、故障恢复与偏好保留 |
| `tui` | 按操作表逐键验证导航、详情、筛选、跨筛选勾选和批量编辑、路径补全、导入刷新与修复、切换、删除、探测、备份恢复、帮助和取消退出 |
| 自动化与终端 | `--help`、四组 `--schema`、JSON/YAML、`__complete`、`__command_metadata`、`__kn_env`、`current --prompt`、`current --get-*`、真实 zsh `kn` 与自定义快捷名；中英文、CJK、窄屏、非 TTY 和禁色 |

每批记录 `能力或入口 → 基线与候选 SHA → 场景和输入 → 预期差异 → 实际结果与证据路径`。在隔离环境使用等价初始数据，比较输出、退出码和操作后的目录、文件、引用与副本。机器协议保留跨版本字节对照，交互同时验证可达性与结果。只有替代路径验证通过才能删除旧实现。整版重跑完整清单，不能仅凭包级测试、覆盖率或历史 E2E 结果放行。

## I 阶段

- [x] I0–I1 命令目录基线、约束及反例。
- [x] I2–I4 备份恢复、删除、导入、探测与查询命令。
- [x] I5–I7 切换、进程、编辑、终端及根包测试归属。
- [x] I8 全仓对照、完整验收与独立复核。

## H 阶段

- [x] H0–H2 冻结测试基线，整理激活、导入与刷新测试。
- [x] H3–H4 整理全屏任务、事务和恢复测试。
- [x] H5–H7 验证共享规则，复核 CLI、连接、协议、归档和集成工作流。
- [x] H8 逐项核对原测试、覆盖率、质量报告与独立评审。

## G 阶段

- [x] G0 保存 `f2ecff5` 测试事件及文件归属基线。`go test -json -count=1 ./internal/...` 的本地记录为 `results/batch-G-f2ecff5/G-before.json`，含子用例 1,214 通过、1 个辅助入口跳过。
- [x] G1 根包启动、绑定与分派整理。
- [x] G2–G3 隔离夹具与公共能力测试归位。
- [x] G4–G6 单命令、集成工作流与业务规则复核。
- [x] G7 验收定位、行为与覆盖率对照、独立评审。见 [G 阶段复核](review.md#g-阶段复核)。

## 版本交接与需求追踪

[安全补丁](../2026-12-28-0.5.2-security/review.md)已发布。保留 G01–G03 的行为和回归测试。下表是原混合工作区与新版本的对应关系，同一原编号可涉及多个验收项。

以 `d9a8c86` 为起点，按项迁入 `bce6e13` 的改进。下表列本分支的主要落地提交。九项计划内实现均已完成，验收依据见[分批记录与整版复核](review.md#e1-完整候选整版专项复核)。后续兼容性建议、覆盖率告警及发布前未执行的检查见[干净批次](review.md#干净批次)。

| 交付项 | 复用的已有工作 | 实施与复核 | 本版验收证据 |
| --- | --- | --- | --- |
| V01 环境模型 | `catalog`、`managed` 调用链盘点 | A4、B2 `b61c3c3` | 只读检查、外改接管和替换的历史记录回归 |
| V02 激活与会话 | G07 生效配置、默认入口拆分 | B3、D3 `26765dd`、`38b38e3` | 命名空间摘要复核、隔离副本与真实 zsh |
| V03 接入与修复 | G04 提交结果和 CLI/TUI 调用方一起迁入 | B4、D2 `b7389d8`、`464b677` | 混合导入实际 ID、修复 8 组对照、模拟 SSH 取消 |
| V04 探测与备份 | G06 探测错误分类 | B5、B6、D2 `3286abe`、`3351e64`、`460f6f0` | 探测 90 组对照、取消与保存失败、双向备份恢复 |
| V05 存储与连接 | `library` 包内整理、G05 共享客户端 | B1、B3、B5 `2d9ffb0`、`3286abe` | 旧库迁移、事务恢复、外部认证与重定向拒绝 |
| V06 命令适配 | G06 会话窄接口、终端职责整理 | D1–D3、E1 `38b38e3`、`8f9d477`、`5a2d6ee` | 16 个公开命令及隐藏入口、前台 shell 18 组对照 |
| V07 全屏与选择器 | G06 对话框与任务、G08 布局、视觉基线与对应更新日志 | C1、D3、E1 `4509acf`、`add9eb0`、`9be6bdd` | 四档画面对照旧快照，全屏焦点与退出对照正式补丁 |
| V08 机器协议 | G06 `terminal/protocol` 与四个 Schema 对照 | A4、D1、D2 `cee78dd`、`62947e1` | 四份 Schema、历史引用、JSON/YAML 和 Shell 字段字节对照 |
| V09 共享能力与治理 | G06 `locale`、`render`，G09 知识库与门禁 | A3、C1、E1 `3f58810`、`415a14a`、`e44a662`、`b208c7b` | 41 包依赖、58 页文档、命令和存储导出面复核 |

#### 0.6.0 冻结范围的本地核验

2026-12-29，按上表及[验收矩阵](plan.md#验收矩阵)逐项复核。下列定位来自 `6e65802` 的 `COVERAGE_BASE=v0.5.2 make verify`（`results/quality-vbvcqr3w/test.json`）。它们与上表的分批对照共同作为本版依据。`report.json` 的 13/13 对应 [0.5.0 冻结清单](../2026-12-22-ssh-import/plan.md#验收追踪)，包括 V10-AC01，编号只在各版规格内有效。

| 交付项 | 本地结果 | 代表性测试 |
| --- | --- | --- |
| V01 | 通过 | `go:environment.TestReconcileAdoptsValidExternalEdit`、`go:environment.TestReconcileRejectsBrokenConfig` |
| V02 | 通过 | `go:activation.TestNamespaceRejectsChangedDigestOnReread`、`go:activation.TestSessionReferencesAndFailedSwitch` |
| V03 | 通过 | `go:commands/import.TestImportCountsCommittedIDsInsteadOfPreviewActions`、`go:importing.TestRepairPreviewAndCommit`、`go:commands.TestSSHSelectionAndOpenFailureReleaseControl` |
| V04 | 通过 | `go:probe.TestSaveProbeCanceledAfterDigestCheck`、`go:backup.TestArchiveSnapshotFormats`、`go:backup.TestRestoreRechecksDestinationAfterConfirmation` |
| V05 | 通过 | `go:storage.TestStorageCrashRecovery`、`go:storage.TestMigrationRechecksFilesAndRetries` |
| V06 | 通过 | `go:commands.TestRootCommandRouting`、`go:commands.TestOfflineMetadata` |
| V07 | 通过 | `go:cli/selector.TestProbePickerOriginOnScreen`、`go:tui.TestRestoreSuccessVisibleAfterReloadFailure` |
| V08 | 通过 | `go:commands.TestSchemaOffline`、`go:protocol.TestMachineWriteFailure` |
| V09 | 通过 | `go:interaction.TestSwitchNoticeReadOnlyDirectory`、`go:commands.TestRootHelpIncludesEveryCommandOnce` |

G 阶段迁移后，V03 的 `TestSSHSelectionAndOpenFailureReleaseControl` 位于 `go:integration`。上表保留原批次 ID。当前历史回归定位见 [0.5.0 验收追踪](../2026-12-22-ssh-import/plan.md#验收追踪)。

本地结果不包含 PR 安全作业。初次 CI 的模拟 SSH 夹具告警、后续修复与候选检查以 [PR #44](https://github.com/hzhq1255/kubenav/pull/44) 的审阅串和对应提交为准。

- [x] 确认补丁基线已包含三项修复，按批次核对重叠文件，特别是生效配置、预览保护和本地化文案。禁止直接用旧工作区覆盖补丁。
- [x] 为每项记录已复用的提交、仍需实现的部分及本版验收证据。选择器视觉变化与原补丁输出分开比较，补丁中的安全回归必须继续通过。

## A · 先确定哪些状态必须一起更新

- [x] A1 从 `v0.5.2:internal/terminal/wiring.go` 追踪入口、共享用例、写入与失败路径，列出下表。迁移后见[命令入口](../../../internal/commands/cli.go)与[用例组装](../../../internal/wiring/services.go)。
- [x] A2 识别同名路径、存储依赖和质量检查中的路径约束，给出首轮迁移顺序。
- [x] A3 实施前固定干净的基线 SHA、旧二进制、临时 HOME 与合成库；记录机器输出、交互、覆盖率和存储性能基线。核对每个领域的文件清单，跨包按实际归属合计，避免重复计数。
- [x] A4 复核下表与依赖图，给每条失败路径绑定现有用例或补测任务。确认锁顺序、失败后状态和回退方式后再进入 B。

| 调用路径 | 业务判断与写入边界 | 必须验证的失败路径 |
| --- | --- | --- |
| `ls/show/edit`、TUI 目录 | [目录读取](../../../internal/environment/catalog.go)检查配置；[编辑](../../../internal/environment/edit.go)在事务中复核后批量提交 | 查询不触发接管；批量编辑中任一目标过期，整批不写 |
| `use/current/ns`、`shell/run` | [生效配置](../../../internal/activation/effective.go)识别来源，[会话](../../../internal/activation/session.go)协调副本，存储管理租约 | 候选与提交的摘要不一致时拒绝切换；启动或关联失败清理本次副本 |
| `rm`、TUI 删除 | [删除计划](../../../internal/activation/remove.go)在默认锁、库事务内按顺序复核身份、摘要、引用和默认指向 | 确认后新增副本或目标变为全局默认时拒绝删除，保留原件 |
| `import/repair`、TUI 刷新 | [导入计划](../../../internal/importing/plan.go)重算决策；[刷新](../../../internal/importing/refresh.go)先取默认锁再取库锁；修复由存储保全原件 | 来源读取或预览失败不提交；过期计划不能覆盖外改；事务报错不返回成功 ID |
| `probe`、TUI 批量探测 | [探测用例](../../../internal/probe/probe.go)在库锁外请求，保存前复核摘要；[批次循环](../../../internal/probe/batch.go)由 CLI 和 TUI 共用 | 请求取消不虚构响应；完成后保存失败保留响应，旧结果不覆盖新配置 |
| `backup/restore`、TUI 恢复 | [编排](../../../internal/backup/transfer.go)调用[归档实现](../../../internal/backup/archive.go)，存储负责快照与恢复发布 | 取消或目标库变化时不覆盖；旧快照仍可读；恢复保留用户偏好 |

### 首轮依赖决策

1. [A3/A4 核对记录](baseline.md)列出本次决策和验证依据。B1 保留 `catalog` 和 `managed`，B2 分别迁入 `environment/model` 和 `environment`。`storage` 只依赖纯模型，保持接管协调与存储分离。
2. `activation` 暂留删除协调与会话，不为目录对称拆开默认锁与库事务。`importing` 通过已有默认引用接口协作。`probe` 通过生效配置读取接口获取当前环境。
3. 先迁出现有 `commands/probe`，再创建同名 CLI 包。`backup.NewTransfer` 组装用例，`backup.New` 保留归档能力。迁移期间每个入口只注册一次。
4. `commands` 顶层只保留根入口与真实子命令。A4 需列出 CLI 专用 Schema、输出与选择器的调用方，明确共享代码位置。禁止新增占位目录、复制协议类型或让子命令回引根包。

## B–E · 实施顺序与验收

各行可单独验证和回退。勾选表示本批实现及本地验收通过。只有独立代理复核对应提交、阻断项清零后才开始下一批。

| 状态 | 任务 | 前置 | 验收重点 |
| --- | --- | --- | --- |
| [x] | B1 将 `library` 整体更名为 `storage`，不改事务算法与磁盘路径 | A4 | 同步 [SQL 依赖门禁](../../skills/architecture-review/scripts/check_boundaries.py)、[覆盖率统计](../../../tests/coverage.py)、[性能测试](../../../tests/benchmark.py)及其测试夹具；确认存储覆盖率分母非零，旧库、锁、快照与故障恢复通过 |
| [x] | B2 将目录查询、编辑迁入 `environment`，明确状态转换 | B1 | 普通检查只读；外改接管保留历史并重置结论；正式替换清空历史；无循环依赖 |
| [x] | B3 迁出 `activation`，保留会话与命名空间 | B2 | `TestNamespaceRejectsMixedSnapshot`、`TestRemovalRechecksSessionCountAndIdentity`、`namespace-switch`、`session-failures` |
| [x] | B4 迁出 `importing`，归拢去重和刷新决策 | B3 | 新增、跳过、刷新、修复与假 SSH 取消；`TestImportResultRequiresSuccessfulTransaction` |
| [x] | B5 迁出 `probe`，将批次执行与取消规则移出终端 | B3 | CLI/TUI 同一批次的结果顺序、部分结果和取消语义一致；`probe-loopback` |
| [x] | B6 将 `transfer` 合入 `backup`，保留归档兼容 | B2 | `TestSnapshotFormatsAndRestore`、`TestBackupWaitsForConcurrentRefresh`、`backup-restore` |
| [x] | C1a 提取 `common/locale`、`common/render` 与 `common/localfs` | B4–B6 | 语言、字格、路径及依赖正反例通过；机器输出保持一致 |
| [x] | C1b 迁入选择器布局及视觉基线 | C1a | 60/80/120/275 列、长标签、CJK、焦点与禁色验证 |
| [x] | C1c 收窄全屏依赖 | C1b | 移除 `terminalUI.backend app` 依赖，保留作用域、切换提示、探测及 SSH 交接检查 |
| [x] | C1d 分离共享呈现与本地路径补全 | C1c | 两端共享扫描限制；保留迟到结果丢弃、控制字符和字格规则 |
| [x] | C1e 迁出两端共用的交互步骤与字段 | C1d | 来源选择、详情与预览、探测及错误身份保留，不引入命令或屏幕依赖 |
| [x] | C1 独立 `internal/tui` 与状态测试 | C1e | 焦点、确认、取消、SSH 交接、非 TTY 与 Race 通过 |
| [x] | D1a 独立 `internal/protocol` | C1 | 四份 Schema、JSON/YAML、空值、枚举和写入错误对照 |
| [x] | D1 用 `ls/show` 试点根注册与最小子命令结构 | D1a | 每个命令默认只含 `command.go` 和测试；帮助、筛选、表格、Schema、JSON/YAML 对照通过 |
| [x] | D2a 迁移 `path/current` | D1 | 路径、提示符和单字段逐字节对照，保留偏好与库初始化旁路 |
| [x] | D2b 迁移 `edit/rm` | D2a | 编辑差异、删除阻断、预览写失败与确认后复核通过 |
| [x] | D2c 迁移 `backup/restore` | D2b | 备份结果、恢复预览失败与取消、双向恢复和非空目标拒绝 |
| [x] | D2d 迁移 `repair` | D2c | 专用读取、完整预览、取消、错误脱敏和救援副本通过 |
| [x] | D2e 迁移 `import` | D2d | 来源、SSH、刷新、预览失败、取消与实际写入计数 |
| [x] | D2 迁移 `probe` 并核对写命令 | D2e | 预览写失败、拒绝、过期、脱敏和退出码回归通过 |
| [x] | D3a 迁移 `use/tui` 及默认入口 | D2 | 裸命令、选择快照、切换提示、全屏启动与非交互拒绝 |
| [x] | D3b 迁移 `ns` | D3a | 作用域错误优先级、直接切换、候选快照、过期拒绝及输出错误 |
| [x] | D3 迁移 `shell/run` 并核对入口 | D3b | 裸命令、选择器、进程标准流、信号、会话、真实 zsh、补全及命令元数据通过 |
| [x] | E1a 提取 `cli/view` 共用排版 | D3 | 完整预览检查、颜色、宽度、CLI 与全屏依赖边界 |
| [x] | E1b 迁移 `ls` 排版和布局测试 | E1a | 颜色字节、列宽、可用性、空库和筛选无匹配 |
| [x] | E1c 迁移 `show/current` 详情排版 | E1b | 选择结果、多文件来源顺序、窄屏引用、机器输出旁路 |
| [x] | E1d 迁移备份结果与恢复预览 | E1c | 输出分流、预览短写、确认与发布顺序、双向恢复 |
| [x] | E1e 迁移编辑与删除预览 | E1d | 元数据差异、删除脱敏、引用阻断、预览完整性、提交失败 |
| [x] | E1f 迁移修复预览与结果 | E1e | 专用读取、预览短写、确认、救援副本、提交后输出错误 |
| [x] | E1g 迁移导入与刷新预览 | E1f | 完整预览、SSH 交接、上下文顺序、取消、刷新和实际写入计数 |
| [x] | E1h 迁移探测结果排版 | E1g | 同名条目、诊断顺序、身份检查、服务结论与机器输出 |
| [x] | E1i 迁移 `use/ns` 切换结果排版 | E1h | 外改接管、作用域、覆盖提示、选择快照与结果写入错误 |
| [x] | E1j 提取 `cli/selector` 与视觉基线 | E1i | 环境和命名空间选择、筛选与焦点、异步刷新、取消、编号回退、四档基线 |
| [x] | E1k 提取 `cli/console` | E1j | 行式提问与确认、限制预读、路径补全、取消与终端模式恢复 |
| [x] | E1l 迁移导入来源与上下文菜单 | E1k | 本地路径编辑、来源选择、上下文顺序和去重、SSH 可中断输入与确认隔离 |
| [x] | E1m 迁移编辑与导入共用的管理信息表单 | E1l | 名称校验、分组与标签候选、清空、取消和确认输入隔离 |
| [x] | E1n 迁移环境与命名空间编号菜单 | E1m | 筛选、原始编号、完整 ID、交互重试、重定向输入与选择快照 |
| [x] | E1o 统一离线 Schema 注册和请求识别 | E1n | 空依赖注册、四份 Schema、字面参数、诊断及退出码 |
| [x] | E1p 迁移帮助与补全元数据 | E1o | 16 个命令、帮助分组与排版、选项顺序、离线元数据和 zsh 快捷帮助 |
| [x] | E1q 迁移 zsh 环境操作和条目补全 | E1p | 作用域、路径、快照复核、补全字节及真实插件行为 |
| [x] | E1r 独立语言偏好读取与初始化 | E1q | 默认文件、目录锁、读取边界、语言选择、备份隔离和机器请求旁路 |
| [x] | E1s 迁移 shell 与 run 的子进程适配 | E1r | 流、信号、掩码、退出状态、交互提示和副本回收 |
| [x] | E1t 迁移 SSH 交接和导入来源采集 | E1s | 前台检查、终端恢复、可中断选择与确认隔离、全屏回调 |
| [x] | E1u 迁移选择器入口 | E1t | 环境选择、命名空间回退、目标快照、探测复用和 shell 输入隔离 |
| [x] | E1v 迁移配置目录与活动库路径解析 | E1u | 旧目录、覆盖优先级、相对路径、离线入口和初始化时机 |
| [x] | E1w 迁移命令分派 | E1v | 裸调用、可见命令、语法错误、帮助、zsh 隐藏入口和偏好加载例外 |
| [x] | E1x 迁移全屏启动 | E1w | 真实终端检查、双语诊断、全屏启动与恢复回调 |
| [x] | E1y 迁移退出码与诊断 | E1x | 子进程状态透传、错误身份、取消和探测多行诊断 |
| [x] | E1z 分离活动库和用例组装 | E1y | 保留迁移备份、会话标记和运行时共享，命令不直接访问存储 |
| [x] | E1 核对调用方并移除旧 `terminal` 根包 | E1z | 无旧入口或遗留依赖；逐包文档和视觉基线归位 |
| [x] | E1 完整候选验收 | E1 | `b208c7b` 干净批次通过，三重基线、兼容性、性能、质量与整版架构治理见[评审记录](review.md#e1-完整候选整版专项复核)；独立复核已关闭 P1 |

## F · 收缩跨包导出面

起点 `4ac639d`。保留公开用法、机器协议、存储和归档格式。逐批核对调用点、原有断言和失败后状态，提交后独立评审。回退时按批一起恢复调用方、测试和契约。

- [x] F1：`commands` 根包仅导出 `Execute`，对照命令注册、帮助、元数据、Schema 和退出码。
- [x] F2：切换提示只依赖读取能力；收回 `kube` 内部读取函数，删除仅供测试的重复包装，保留校验断言。
- [x] F3：收回选择器和展示工具的内部函数，保留模拟屏幕、编号选择、颜色和宽度测试。
- [x] F4：跨包测试改用事务、快照和副本接口；隐藏具体存储会话和通用回调，保持每次加锁范围。整版复核依赖、兼容性和覆盖率。

## 每批执行顺序

1. **先测。** 固定起点 SHA，列明受影响的入口、成功结果、失败后状态及旧版对照。行为不变的迁移先在旧实现运行特征测试，缺少断言先补齐。缺陷修复、新行为和新增依赖约束先写测试，确认因预期原因失败，记录命令和原因。不要人为破坏正确实现来制造失败。
2. **实现与重构。** 只做让测试通过所需的修改，复跑同一组测试后再整理代码。迁移前后对照测试清单、子用例和关键断言，不能只比较总数。每次整理后重跑受影响的测试。
3. **本地验收并提交。** 按下方清单完成验证、架构自查和文档同步。核对暂存内容，每批独立提交到治理分支。未通过验收的批次不得标为完成。
4. **提交后独立评审。** 每批交给独立代理只读审阅起点到最新提交的完整差异，检查遗漏、兼容性、测试证据和失败后状态。记录审阅 SHA、分级发现与结论。有问题时先补复现测试，修复后另行提交，交原代理复核；P0/P1 未清零或功能缺失时暂停下一批。P2/P3 记录处理决定。后续记录注明对应提交，不改写已审历史。

## 每批收口

- 记录基线与候选、变更包、调用方、失败后状态及证据路径。开发中运行 `python3 .agents/skills/architecture-governance/scripts/scope.py --worktree`，按[职责复审阈值](../../../docs/release.md#职责复审阈值)复核新增及存量命中。
- 同批调整依赖门禁和反例、文档映射及工程脚本。执行 `make check` 和受影响测试；写入、交互、兼容变化按[方案](plan.md#分批实施与验收)追加检查。禁止把旧包测试因路径变化未执行计作通过。
- 回退时一起撤回该批实现、调用方、门禁和文档。若下游已迁移，按依赖逆序回退，不操作用户库。最终按整版差异评估，不按单批规模放行。
