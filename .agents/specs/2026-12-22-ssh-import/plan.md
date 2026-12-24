# KubeNav 0.5.0 技术方案

2026-12-22 冻结需求，2026-12-23 将开发和兼容性对照基线更新为 `v0.4.5`（`de5af6f`）。本文是实现设计，未表示功能已经上线。范围以[冻结路线图](../../../docs/roadmap.md)、[交互和探测验收](issue.md)及[机器输出规格](../2026-12-16-machine-output/issue.md)为准。

保留 [0.4.5 已交付的修复](../2026-12-23-quality-closeout/issue.md)。其中 R04 只判断入口目录别名是否应提示覆盖，不改变来源读取；A 批次仍须验证 `软链接/../` 实际读取的文件。F06、F07 不重复排期。

## 交付顺序

| 批次 | 工作与依赖 | 负责验证的模块 |
| --- | --- | --- |
| A | 先验证 SSH 认证交接；路径解析与 SSH 共用来源读取代码，先固定路径样例再合入认证改动 | `importconfig`、`localfs`、`backup` 验证读取目标，`terminal` 验证交互 |
| B | 受管 YAML 修复和刷新差异共用校验与预览数据，依赖 A 的来源语义 | `library` 验证原件保全及崩溃恢复，`importconfig` 验证过期计划拒绝 |
| C | 探测机器输出、管理列表共用一次判定；离线 Schema 依赖最终输出类型。先验证存储兼容，再接入展示 | `commands/probe` 验证分类，`library` 验证历史，`terminal` 验证输出 |
| D | 路径补全、TUI 批量分组和标签、独立 Shell 反馈 | `directory` 验证批量原子性，`terminal` 验证输入、标准流及退出码 |

## A · 来源读取

### SSH 密码认证（F02）

`importconfig` 把一次 SSH 来源打开到 `OpenSource.prepare` 完成视为同一次读取。主文件、所选 context 的引用文件共用连接。`collectImport` 和 `PlanRefresh` 都要在打开成功后登记释放；打开中途失败由创建者清理。选择取消、无候选、读取失败也走释放。草稿只保留候选数据，不带连接进入写入确认。网络请求和等待用户输入期间不占库锁。

1. `terminal` 判断输入、交互输出和控制终端是否可用。无交互条件时沿用 `BatchMode=yes`；不从管道、确认输入或 GUI askpass 获取密码。交互只允许在导入和刷新建连阶段，落地时同步修订[编码规则](../../../docs/coding-rules.md)的非交互边界。主机信任按 OpenSSH 配置处理。默认首次连接由用户核对指纹并选择是否记住；不代答、不自行编辑信任文件。
2. `importconfig` 接受窄的终端交接能力，负责 OpenSSH 参数、连接和清理。CLI 在前台交接；TUI 通过事件循环暂停全屏输入、恢复终端模式，再运行建连步骤，结束后恢复界面和选中项。不得在 `cancellable` 后台任务里争读键盘。Ctrl-C、超时、恢复失败都终止本次操作，不能继续确认。
3. 交互建连使用本次专有 `0700` 短目录、唯一控制套接字和受监管的 OpenSSH 主进程，不复用用户的控制路径。以控制连接就绪检查为准，不用固定等待。后续文件读取只走该连接，禁止断线后另行认证或直连回退；保留参数转义、读取超时及每文件 16 MiB 上限。密码由 OpenSSH 读取，程序不接收、不记录。关闭时仅终止本次主进程，限时等待、回收子进程，再移除私有目录。

**先做可行性验证**：临时 HOME、独立配置和已知主机文件、回环 sshd、合成凭据、真实 PTY。主文件和两个引用只认证一次；断开控制连接后读取必须失败。分别验证 CLI/TUI、免密、非 TTY、拒绝、主机密钥变化、取消、超时和恢复终端失败。核对进程、套接字、终端回显、用户原连接和库内容。模拟 SSH 通过不能替代此验证。

### 路径解析

区分用户输入的文件系统路径、持久化来源标识和归档成员名。`localfs.Absolute` 的 `Abs` 及 `localSource` 的 `Dir/Join` 会提前折叠 `..`。对本地输入仅展开支持的家目录前缀、补工作目录，保留未解析分量。相对引用以入口文件所在目录为基准，不以末级文件软链目标目录为基准。新建备份的父目录先按文件系统实际解析，保留最终文件名及拒绝覆盖规则。恢复输入同样处理。归档内部仍严格校验成员白名单。

`sshSource` 不在本机用 `path.Clean/Join` 折叠远端 `..`；按原目录拼接并安全转义，交给远端文件系统。旧条目按已存定位符刷新，不猜测已丢失的路径分量。新来源的无歧义普通路径延用既有标识；存在软链歧义时不得仅凭清理后的字符串覆盖旧条目。

回归样例：`root/link → other/sub`，在 `root/config` 和 `other/config` 放不同的合成配置。`root/link/../config` 必须读到 `other/config`。复用于本地、远端引用、备份落点和恢复输入；再测末级软链、失效链接、旧条目刷新和同名不同来源。

## B · 写入安全

### 受管 YAML 修复

拟用 `repair ID --from FILE` 和 TUI 损坏条目的修复入口，共用一个修复用例。以明确提供的可信本地 kubeconfig 恢复指定条目，不猜测缺失凭据。候选必须能按原 context 唯一选中，复用导入的引用内嵌及 `kube.InspectManaged` 校验，不运行认证插件。原文件结构合法且仅摘要变化仍走 `managed.Reconcile`。缺失、非普通文件、超限或无法安全读取原件时拒绝覆盖。

1. 读取原始字节及目录记录，不通过会自动接管的读取路径。记录 ID、目录摘要、磁盘实际摘要、context 和来源。预览故障类别、候选地址和命名空间、影响及原件备份位置；不显示配置正文。候选字节固定在计划中。
2. 用户确认后由 `library` 锁内逐项复核，特别区分目录摘要和损坏文件实际摘要。写入前独占创建权限 `0600` 的原件副本，置于私有备份目录，落盘并回读核验。该副本含敏感信息，不是可直接 `restore` 的整库归档；取消不创建。不能依赖损坏库通过正常归档校验。
3. 沿用事务发布与恢复，修复操作的旧文件校验依据为已确认的实际摘要，不能放宽普通写入校验。保留 ID、路径、来源及管理信息，清空探测历史，不改变全局指向。任何提交前故障保持原件；中断后按事务状态回滚或完成，保留已验证的救援副本。

用损坏 YAML、context 不匹配、断引用、候选不匹配、预览后再次改写、备份失败及事务中断逐项验证。若旧库升级先于修复且被损坏条目阻断，必须在迁移设计中提供原版本可用的修复路径，不能绕过迁移备份。

### 刷新差异（F04b）

`PlanImport` 的刷新决策与 `PlanRefresh` 生成相同的 `ImportItem` 差异值。旧值取当前受管文件，新值取待写候选，比较 API 地址及有效命名空间，区分隐式 `default`。列出真实条目、来源、全局默认和共享引用影响、历史清除；已复制的独立会话不随之改写。CLI/TUI 只渲染。确认后按既定锁序复核目标、磁盘摘要及影响范围，变化则重新预览。覆盖只改过本地 `ns`、同名、并发删除、默认切换、取消和失败。

## C · 探测、列表与机器协议

### 判定与呈现

把 `terminal.probeResultError` 的非本地化判定移入 `commands/probe`，由同一函数返回失败分类或通过。服务失败优先；服务正常时只将明确认证失败判为失败，包含匿名身份。`403`、身份接口缺失和身份检查超时均不能证明认证成功。`terminal` 负责翻译和输出，不重新按 HTTP 码推断。当前环境、指定条目、批量和 TUI 共用该判定。

`saveProbe` 在库锁内复核 ID、记录摘要及当前文件实际摘要，不能仅比较两次目录记录。时间、版本、服务状态和整体结论一次提交。取消发生在发布前则不写；进入发布后按事务结果返回。会话副本和库外路径不回写来源；刷新、修复清空历史，普通元数据编辑与仅切换命名空间不使历史失效。外部合法配置变更经 `managed.Reconcile` 接管时，不沿用旧凭据的整体结论。

`directory.Item.Status()` 保持现有筛选和机器协议语义。另以一次列表共用的 `now` 计算人读可用性：损坏优先不可用；无整体结论、时间缺失、未来时间或已满 24 小时为未知；其余按 `success` 展示。按 [F03](issue.md#050--f03--p1--ls-管理视图) 的最终列序，`ls` 保留默认标记和命名空间，在管理信息后显示历史版本和当前配置的 API 地址，不发网络请求、不清历史。切换选择器仍展示辨认目标所需的信息。

### 活动库、归档和回退

`library.validateSchema` 逐项检查 DDL；`backup` 也校验归档成员。不能沿用旧版本号暗加列或旁文件。方案按[独立版本化约束](../../../docs/architecture.md#活动库迁移与备份适配)处理，实施前先验证下列升级和回退路径。

- **活动库 v3**：`entries` 增加可空 `probe_success`，仅允许 NULL、0、1。`catalog.Probe` 显式区分无结论、失败和成功。保留原服务字段；旧记录一律为 NULL，不据服务状态回填。新建库与迁移库的 DDL 必须通过同一版本校验。
- **升级**：`library` 先按原版本恢复事务，发现活跃旧会话则要求退出后重试。锁内生成、回读迁前 v1 归档并复核文件；失败不升级。按 v1 → v2 → v3 逐步执行，在同一升级事务内提交。拒绝未知版本，不允许旧程序和新程序同时写库。
- **完整备份**：拟为包含整体结论的归档单独升版，保留 SQLite 快照与受管 YAML，排除会话；不引入路线图中另议的 JSON 清单重构或加密。新版继续读 v1，在暂存库补 NULL 后发布。不得以 v1 名义丢弃已有结论。实施前先验证格式及兼容范围，未通过不得发布。
- **回退**：保留新库，用旧程序将迁前 v1 归档恢复到另一个空目录，核对后再切换库路径。该归档不含升级后变更；不原地降级、不覆盖新库。验证旧程序拒绝新库和不支持的归档且不写入。
- **验证**：用 `v0.3.1` 和 `v0.4.5` 二进制分别生成历史库及归档，核对 ID、元数据、文件字节、摘要和服务历史。验证新归档往返保留三种结论，故障注入覆盖备份失败、迁移中断与重试。服务正常但认证返回 401 时，`ls --status 可用` 仍命中，列表显示「不可用」。

### 实时结果与离线 Schema

`probe` 机器模式按稳定 ID 或唯一精确名称解析，不走模糊选择器。沿用 `ProbeCurrent` 和 `ProbeEntry`，保留结果与保存错误并存的情况。输出只取已完成的探测，单目标同样为数组。`id` 为受管 ID，库外和副本为 `null`；`name` 为受管名称或实际 context。无结果时 stdout 为空。批量某项无法读取时按目标 ID 向 stderr 报脱敏诊断，不伪造探测失败行；保存失败时保留已得行，进程非零，`success` 仍指探测本身。

`service.version` 无版本时为空字符串。`authentication.attempts` 无请求为 `[]`，每次记录 `apiVersion` 和 `httpStatus`，未收到响应为 `null`。枚举显式映射，不转换本地化文案：

| 范围 | 机器值 |
| --- | --- |
| 共用失败分类 | `permissionDenied`、`tlsError`、`networkUnavailable`、`timeout`、`invalidConfig` |
| 服务 | `available`、`authenticationFailed`、`externalAuthenticationRequired`、`invalidServiceResponse`、`unexpectedServiceStatus` |
| 认证 | `notChecked`、`verified`、`failed`、`unverified`、`unsupported`、`invalidReviewResponse`、`reviewServerError`、`unexpectedReviewStatus` |

按[机器输出规格](../2026-12-16-machine-output/issue.md)由 `terminal` 对实际 DTO 生成 Schema。先把 `current` 的动态映射换成具名结构，对照 `v0.4.5` 核查空值、字段顺序和既有输出；再引入经依赖审查的反射库。`--schema` 在参数校验后、任何业务读取前返回。独立校验器覆盖正常输出、部分失败、引用为 null、字段缺失和空数组，不能仅验证生成器自身的样例。

## D · 交互细节

- **向导路径补全**：CLI 交互向导和 TUI 本地文件输入共用候选逻辑。按当前目录和文件名前缀列出候选，多项先补公共前缀，目录可继续补全。保留用户路径分量，支持空格和中文。只枚举本地目录，不读取文件内容，不补全远端路径；非交互输入和 zsh 参数补全不变。
- **TUI 批量分组和标签**：按稳定 ID 勾选，明确展示筛选后隐藏的已选数量。分组选项区分不变、设置和清空，标签按增删处理，保留未涉及的值。预览逐项变化，默认取消。将 `directory.Edit` 的校验复用于单项和批量，在一次事务里复核全部原管理信息后一次 `Apply`。拒绝重复 ID、删除或并发改名，任一冲突整批不写；测试摘要、历史和配置字节未变。
- **独立会话反馈（F05b）**：`terminal.launch` 仅对真实交互 `shell` 在 `Start` 和 `Attach` 均成功后向提示流报告环境、命名空间、隔离范围及退出方式。值来自已创建的副本，不重查全局默认。`Wait` 后提示已返回，清理失败单独报告。原地切换只报切换结果。对照 `run`、非 TTY、启动失败、非零及信号退出，核对标准流、父环境、退出码和副本清理。

## 验证与交付

- 开发时按批次跑受影响包和定向场景。探测用 `python3 tests/e2e.py --case probe-loopback` 扩展混合结果：一项正常、一项认证失败、一项配置不可读、一项响应后被刷新。断言三条已完成的结果按 ID 归属、不可读项只报诊断、过期结果未落库、进程非零。用固定时钟覆盖 24 小时前一刻、恰好到期与过期，不实际等待。
- 交互测试用临时 HOME、独立库、合成凭据及 tmux，覆盖 60/80/120 列、中英文、宽字符、非 TTY、`NO_COLOR` 和 `TERM=dumb`。旧协议、库和备份使用历史二进制及独立样例，不能把同一实现的往返当作兼容证据。
- 每批交付前核对帮助、补全、契约索引、使用手册、Skill 和变更日志，完成架构评审。最终按[测试规范](../../../docs/testing.md)及[发布流程](../../../docs/release.md)验收；真实 SSH、目标集群、旧库迁移及回滚须在授权环境另行验证。

## 验收追踪

2026-12-24：[主线验收](review.md#050-主线验收)覆盖下表 10 项需求、13 条验收条件。外部验收、修订与发布前待核事项单独记录，不计入自动化引用数。

以下编号仅用于本版本，按 A 至 D 批次排列。F09 并入 V05、V06。按[质量报告约定](../../../tests/README.md#需求追踪与质量报告)，`tests/report.py` 读取本表，`-` 表示尚无自动化证据。外部验证及人工评审另记，不折算为自动化通过。

冻结需求：V01 V02 V03 V04 V05 V06 V07 V08 V09 V10

| 验收 ID | 验收条件 | 证据 |
| --- | --- | --- |
| V01-AC01 | A · F02：CLI/TUI 导入和刷新由 OpenSSH 认证一次，主文件与引用共用连接；免密仍可用，非交互不等待 | go:terminal.TestSSHImportAndRefreshShareControl go:terminal.TestTUISSHScreenHandoff go:commands/importconfig.TestSSHControlLifecycle go:commands/importconfig.TestSSHControlUserIgnoreUnknown go:commands/importconfig.TestSSHControlLegacyForkOption e2e:fake-ssh |
| V01-AC02 | 拒绝、断连、取消及超时均清理临时资源，保留原库和用户连接，不保存密码，主机信任由 OpenSSH 处理 | go:commands/importconfig.TestSSHControlHandoff go:commands/importconfig.TestSSHControlFailure go:commands/importconfig.TestSSHControlStopsProxyGroup go:commands/importconfig.TestSSHControlProbeFailure go:commands/importconfig.TestSSHControlEscalatesBeforeWait go:terminal.TestSSHSelectionAndOpenFailureReleaseControl go:terminal.TestSSHChoiceCancellation go:terminal.TestTUISSHImportCancellationStopsRead go:terminal.TestSSHBatchParentTermination go:terminal.TestTUISSHCancelDuringContextSelection go:terminal.TestTUISSHRestoreFailureStopsAfterCleanup |
| V02-AC01 | A · 本地、SSH、备份和恢复按真实文件系统解析软链接与父目录，引用基准正确，旧来源仍可刷新 | go:terminal.TestImportSymlinkParent go:terminal.TestBrokenSymlinkParent go:terminal.TestBackupRestoreSymlinkParent go:terminal.TestImportRotatedLinkPrefersStoredLocator go:terminal.TestImportOpenPinsSymlinkParent go:terminal.TestSSHStoredPathLiteralAndCleanAlias go:terminal.TestSSHRejectsUnsafePhysicalDirectory go:terminal.TestImportExecEquivalentParent go:terminal.TestInaccessibleParentRejected go:catalog.TestImportPrefersExactSourceBeforeCleanAlias go:catalog.TestImportRejectsAmbiguousSourceSpellings go:terminal.TestImportRejectsSourceAliasAfterPreview go:terminal.TestSSHAbsoluteRootParentMatchesOldSource e2e:fake-ssh |
| V03-AC01 | B · 损坏 YAML、context 不符或引用失效时先预览，确认后复核、备份原件再修复，保留 ID 和管理信息 | go:commands/importconfig.TestRepairPreviewAndCommit go:commands/importconfig.TestRepairLeavesValidEditsForReconcile go:library.TestRepairPreservesOriginal go:library.TestRepairV1RequiresMigrationAfterRepair go:terminal.TestRepairCLIRequiresExactIDAndConfirmation go:terminal.TestTUIRepairSelectedDamagedEntry go:terminal.TestRepairCLIDamagedV1DoesNotMigrate go:terminal.TestRepairPreviewTerminalWidths go:terminal.TestTUIRepairPreservesTrailingSpaceInCandidatePath go:terminal.TestTUIRepairRedactsAPIPathAfterConfirmation e2e:historical-cli-protocol e2e:local-multi-legacy-refresh |
| V03-AC02 | 取消、候选不符、并发修改或备份失败不覆盖原件，事务中断可恢复 | go:commands/importconfig.TestRepairRejectsCandidate go:commands/importconfig.TestRepairCancelAndStalePreview go:commands/importconfig.TestRepairBackupConflict go:library.TestRepairRejectsStaleOrUnsafeTarget go:library.TestRepairInterruptedTransaction go:library.TestRepairReadbackRejectsBadRescue go:library.TestRepairConcurrentPlans go:terminal.TestRepairCLIFailureDoesNotOverwrite go:terminal.TestRepairErrorsAreRedacted go:library.TestRepairInterruptedRescueWrite go:terminal.TestRepairRequiresCompletePreview go:library.TestRepairV1RejectsCorruptDatabase go:library.TestRepairV1IgnoresUnrelatedMissingConfig e2e:local-multi-legacy-refresh |
| V04-AC01 | B · F04b：刷新展示地址、命名空间和共享影响，覆盖仅本地修改过命名空间的情况；取消或计划过期不写入 | go:commands/importconfig.TestRefreshDiffLocalNamespace go:commands/importconfig.TestRefreshSelectedUsesPreviewedCandidate go:commands/importconfig.TestRefreshDiffCandidateAndCancellation go:commands/importconfig.TestRefreshRejectsInvalidExternalEdit go:commands/importconfig.TestRefreshRejectsChangedTarget go:commands/importconfig.TestRefreshAdoptsExternalEdit go:library.TestManagedRefreshPreconditions go:library.TestManagedRefreshCommitFailure go:library.TestManagedRefreshCrashRollback go:terminal.TestRefreshPreviewIdentifiesManagedTarget go:terminal.TestCLIRefreshPreviewLocalNamespace go:terminal.TestTUIRefreshPreviewResponsive go:terminal.TestTUIImportAndSourceRefreshWaitForConfirmation go:commands/importconfig.TestRefreshDefaultDirectoryEntry go:commands/importconfig.TestRefreshDefaultResolutionFailure go:commands/importconfig.TestRefreshDanglingDefault go:commands/importconfig.TestImportDuplicateAfterExternalEdit go:commands/importconfig.TestRefreshBatchRetainedDigests go:terminal.TestRefreshRequiresCompletePreview go:commands/importconfig.TestRefreshPreviewHidesServerPaths go:terminal.TestImportFocusWithHiddenAPIPath go:terminal.TestTUIRejectsEmptySelectionAndSupportsCancellation e2e:local-multi-legacy-refresh |
| V05-AC01 | C · probe 三种范围均输出等价 JSON/YAML 数组，区分服务、认证与整体结论；部分失败保留已完成结果和退出码语义 | go:commands/probe.TestFailureReason go:terminal.TestProbeMachineTargets go:terminal.TestProbeMachineNoResponseAndExternalAuth go:terminal.TestProbeMachineKeepsResultOnSaveFailure go:terminal.TestProbeMachineStatusCodes go:terminal.TestProbeMachineInvalidOptions go:terminal.TestProbeResultExitDecision go:terminal.TestLateProbeCancellationKeepsPublicationResult go:terminal.TestProbeCancellationBeforeSaveKeepsResponse go:terminal.TestTUIProbeCancellationBeforeSave go:terminal.TestTUIProbeCancellationReachesRequest go:terminal.TestTargetMatchingHelp go:terminal.TestV011MachineOutputBytes go:terminal.TestProbeHumanDiagnosticsOmitPrivateErrors go:terminal.TestProbeTargetReadDiagnostics go:terminal.TestProbeReloadDiagnosticKeepsResult go:terminal.TestProbeMachineDiagnosticLines go:terminal.TestProbePickerOriginInNumberedStderr go:terminal.TestProbePickerOriginOnScreen go:commands/probe.TestProbeCancellationAtCompletion go:kube.TestProbeParentCanceledDuringRequestHasNoResult e2e:probe-loopback |
| V05-AC02 | 按既有范围保存整体结论，不存认证过程；旧记录无结论，跨版本迁移、备份和回退可验证 | go:catalog.TestProbeOutcomeLifecycle go:commands/probe.TestProbeAdoptsExternalEdit go:commands/probe.TestProbeSavesAuthenticationFailureWithAvailableService go:commands/probe.TestProbeKeepsResultWhenDiskChangesDuringRequest go:commands/probe.TestSaveProbeCanceledAfterDigestCheck go:commands/probe.TestProbeCurrentRejectsHistoryForDifferentCredentials go:commands/probe.TestProbeRelativeReferencesUseOriginalDirectory go:commands/activation.TestReadActiveRejectsRetargetedOrigin go:commands/activation.TestReadActiveReportsAdoptionFailureButCurrentStillDisplays go:commands/activation.TestReadActiveDoesNotClaimExternalOrigin go:commands/activation.TestReadActiveBindsOriginalTargetDuringLoad go:commands/activation.TestProbeCurrentCanceledBeforeAdoption go:commands/probe.TestProbeEntryCanceledWhileWaitingForLibraryLock go:managed.TestReconcileAdoptsValidExternalEdit go:managed.TestReconcilePreservesHistoryForMatchingDigest go:library.TestProbeOutcomeStorage go:library.TestMigrateLegacyProbeHistory go:library.TestMigrationWaitsForLiveCopies go:library.TestMigrationRecoversBeforeBackup go:library.TestMigrationCommitFailurePreservesV2Digest go:library.TestMigrationRechecksFilesAndRetries go:library.TestMigrationBackupPathSameSecond go:library.TestMigrationRechecksInventoryAfterBackup go:library.TestSnapshotFormatsAndRestore go:library.TestSnapshotProbeIsNotActiveV2 go:library.TestRepairV2KeepsOriginalSchema go:library.TestRepairV2RejectsCorruptDatabase go:backup.TestArchiveSnapshotFormats go:backup.TestMigrationBackupRequiresSuccessfulReadback e2e:historical-cli-protocol e2e:previous-v2-protocol |
| V06-AC01 | C · F03：ls 离线显示管理信息和可用性，损坏优先不可用，满 24 小时未知；筛选和机器输出兼容 | go:commands/directory.TestItemAvailability go:commands/directory.TestCatalogAvailabilityAfterExternalEdit go:commands/directory.TestStatusFilterUsesServiceDespiteAuthenticationFailure go:terminal.TestCatalogListAtTerminalWidths go:terminal.TestCatalogListClipsLongValues go:terminal.TestCatalogListHidesUnusedMetadataColumns go:terminal.TestCatalogListTTYKeepsPlainLayout go:terminal.TestCatalogListDumbTerminalUsesASCIIDecoration go:terminal.TestCatalogListMarksGlobalDefaultNotSession go:terminal.TestProbePersistsManagedResultsAndListStaysOffline go:terminal.TestListFilters go:terminal.TestListMachineOutput go:terminal.TestListMachineOutputEmptyAndInvalid go:terminal.TestCatalogMachineProbeTimeAndProblem e2e:probe-loopback e2e:previous-v2-protocol |
| V07-AC01 | C · 四个查询命令离线生成 Draft 2020-12 Schema，拒绝冲突参数，实际 JSON 和解码后的 YAML 通过独立校验 | go:terminal.TestSchemaOffline go:terminal.TestSchemaHelpWidths go:terminal.TestSchemaArguments go:terminal.TestSchemaLiteralFlagDiagnostic go:terminal.TestSchemaOutputContract go:terminal.TestCurrentMachineOutputBytes go:terminal.TestCurrentMachineIndependentReferences go:terminal.TestProbeMachineStatusCodes go:terminal.TestProbeMachineTargets go:terminal.TestProbeMachineNoResponseAndExternalAuth go:terminal.TestListMachineOutput go:terminal.TestListMachineOutputEmptyAndInvalid go:terminal.TestV011MachineOutputBytes e2e:previous-v2-protocol e2e:probe-loopback e2e:zsh-sessions-protocol |
| V08-AC01 | D · CLI/TUI 导入向导共用本地路径补全，支持多级目录、空格和中文，取消不写入 | go:terminal.TestCompleteLocalImportPath go:terminal.TestCompleteLocalImportPathTilde go:terminal.TestLocalImportPathCandidateLimit go:terminal.TestLocalImportPathDiscardsLateResult go:terminal.TestCLIImportPathCancelDuringLookup go:terminal.TestCLIImportPathBlockedOutputCancels go:terminal.TestCLIImportPathRechecksCancellationOnEnter go:terminal.TestCLIImportPathDoesNotReadConfirmation go:terminal.TestTUILocalImportPathCancelDuringLookup go:terminal.TestCLIImportPathBracketedPaste go:terminal.TestTUILocalImportPathPlainSelection go:terminal.TestCLIImportPathEditing go:terminal.TestCLIImportPathNonTTY go:terminal.TestTUILocalImportPathCompletion go:terminal.TestImportCancelledAndInvalidSources go:terminal.TestImportPreviewDuplicatesRefreshAndLegacy go:terminal.TestTUIImportAndSourceRefreshWaitForConfirmation go:terminal.TestTUISSHImportCancellationStopsRead e2e:cli-lifecycle e2e:tui-shared |
| V09-AC01 | D · TUI 按稳定 ID 批量预览和修改分组、标签，取消或任一冲突整批不写 | go:commands/directory.TestPreviewBatch go:commands/directory.TestBatchRejectsInvalidChanges go:commands/directory.TestEditBatchTransaction go:terminal.TestTUIBatchEditSameNameHiddenAndResponsive go:terminal.TestTUIBatchEditConflictRetainsChecks go:terminal.TestTUIBatchEditFocusAtMinimumSize go:terminal.TestTUIBatchEditTagConflictKeepsDraft e2e:tui-shared |
| V10-AC01 | D · F05b：独立 shell 正确提示进入和退出，启动失败不误报，不改变 run、子进程标准流和退出码 | go:terminal.TestShellFeedback go:terminal.TestShellLaunchLifecycle go:terminal.TestShellPromptThreadMask go:terminal.TestShellPromptSkipsUnknownTerminalState go:terminal.TestShellReturnBeforeCleanupFailure go:terminal.TestShellSwitchInPlace go:terminal.TestChildLaunchFailuresAndCleanup go:terminal.TestShellSelectionPreservesPipeAndRunRejectsMissingTarget go:terminal.TestIsolatedRunAndMachineResults e2e:zsh-sessions-protocol e2e:session-failures |
