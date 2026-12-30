# 0.6.2 架构专项评审

基线 `v0.6.1`（`a275770`），进度见 [#46](https://github.com/hzhq1255/kubenav/issues/46)。本页记录开发复核，发布放行另按[发布流程](../../../docs/release.md)判定。

## 范围与风险

| 调用链 | 状态归属、失败后状态 | 证据 |
| --- | --- | --- |
| CLI 命令 → `cli/output` → `cli/view` 或 `protocol` | 命令选择业务路径。输出仅使用准备好的展示数据或公开投影。每次操作只传递首次写错；不重复读取或写历史。 | `TestPrinterIsolation`、`TestAlternativeMachinePrinter`、`TestListPrinterReceivesOnlySelectedModel`、`TestMachinePrinterDoesNotRepeatObservation`、`TestCurrentPrinterFailureDoesNotRepeatRead` |
| 控制台、选择器 → 业务用例 | 菜单或预览未完整写出时保留答案并停止提交。已接管的摘要仍由用例维护，`ns`、`repair` 结果短写不撤回已提交内容。 | `TestIncompleteMenuDoesNotReadAnswer`、`TestNamespaceMenuAndResultShortWrite`、`TestRepairShortResultPreservesCommit` |
| 领域原因 → `interaction` → CLI / TUI | 领域包定义可识别原因，允许引用存储的环境用例适配库错误。`common/errs` 只持有公开说明和独立原因链。主错误决定状态，公开参数不携带下游错误对象。 | `TestDomainDiagnostics`、`TestCLISafeDiagnostics`、`TestTaskSafeDiagnostics`、`TestExitCodePreservesErrorIdentity` |
| 语言选择 → 两端展示 | 每次执行选择语言，英文原文与有限语境决定译文。原始机器字段、控制字符替换、子进程和 SSH 交接由原入口负责。 | `TestLanguagePreservesSelectionAndChildStreams`、`TestNamespaceInvalidNameLocalized`、`TestChineseDomainFailures`、`TestSessionTranslations` |

## 职责复核

`scope.py --from v0.6.1 --head 1d3f682`：38 个生产包、119 个生产文件、增删 4127 行。统计包含旧包删除和新包建立。`common/i18n/zh.go` 767 行，`interaction` 和 `storage` 各 16 个生产文件，`storage` 从 2427 增至 2526 行，`tui` 从 2754 增至 2766 行。按整版范围进入专项。各入口需要同步切换语言类型，迁包提交 `c6ec6ef` 的 110 个外部引用文件已反向替换核对，无其他内容变化。

- `storage` 保留私有文件校验、事务与恢复的唯一写入权。新增文件集中声明库、迁移和事务失败的身份。没有拆出第二个存储实现，锁顺序与数据库格式不变。受管文件读取失败和事务恢复失败分别验证，库错误不经界面反向调用存储。
- `interaction` 新增的诊断映射服务两端，按命名空间、领域操作、公开诊断分别维护。拆成 CLI 与 TUI 两份会重复决定公开范围。全屏事件、焦点、任务与恢复留在 `tui`，不接入 Printer。
- `zh.go` 为固定译表，按语言集中维护，保留单文件并校验缺键和格式参数。`common/errs` 与语言包分别只依赖标准库，互不依赖。
- 回退需同时撤销调用方、错误身份、译表、门禁与测试。未引入新配置格式，不需要转换用户数据。禁止为回退重新提交已经生效的写操作。

## 专项发现及处置

| 发现 | 处置 |
| --- | --- |
| `internal/cli/output/printer.go`：缺机器投影的替代 Printer 验证（K02） | 新增按实例替换的编码函数，在四个命令覆盖读取、格式和失败路径。 |
| `internal/commands/dispatch.go`、`help.go`：帮助首错未传回本次分派（K01） | `helpWriteError` 保留首错，退出仍为 0。`TestHelpFailureIsLocalToDispatch` 修复前实测首错为 nil，修复后通过。 |
| `check_boundaries.py`：CLI 四个包新增 `common/errs` 依赖未登记（K10） | 按包开放使用公开错误的入口，保留 `cli/view`、`protocol` 禁止依赖的反例。45 个包依赖检查通过。 |

上述三项由输出专项评审独立复核关闭。B 批的门禁及跟踪流程已由 Oracle 复核，无 P0/P1；暂存区导出副本 `make check test` 通过。整版 CI、覆盖率和最终差异统计以候选提交及 PR 为准。

Oracle 另发现两个 P1，均在 `1d3f682` 修复并复核关闭：

- `ns/command.go` 和 `repair/command.go` 已提交后若写入失败，原诊断会误报“操作失败”。现明确说明变更已生效、显示失败，保留写错身份。`TestNamespaceMenuAndResultShortWrite` 和 `TestRepairShortResultPreservesCommit` 覆盖中英文、退出 1、文件及摘要。
- `interaction/import.go` 打开来源时取消会丢失关闭错误。现在取消为主因，合并保留打开及清理错误。`TestOpenCancellationKeepsCleanupCause` 在修复前只能取得 `context canceled`，修复后可识别两种原因。选择取消后关闭失败仍返回 1。

## 开发验证

### 整版治理结论

`v0.6.1`（`a275770`）至合并提交 `c10f82e`：38 个生产包、119 个生产文件、增删 4144 行。`zh.go` 769 行，`interaction` 和 `storage` 各 16 个生产文件，`storage` 2526 行、`tui` 2766 行。沿用上述职责复核结论，最后的会话通知修复仅区分底层写错和无错误短写，未改变会话写入所有权。治理完成。

[独立代理审阅](https://github.com/hzhq1255/kubenav/pull/47#issuecomment-8228881022) 对应 `f21176e`，与合并提交的 Git 树均为 `92e8e58`。P0/P1 为零，未解决讨论为零。原审阅代理确认将 [SSH 次要原因链](https://github.com/hzhq1255/kubenav/pull/47#discussion_r5100980570) 和[认证子进程双流测试](https://github.com/hzhq1255/kubenav/pull/47#discussion_r5100980605) 延期至 [#46](https://github.com/hzhq1255/kubenav/issues/46#issuecomment-8228886712)。[主线 CI](https://github.com/hzhq1255/kubenav/actions/runs/52801990505) 五项通过。

### PR 复查与子项证据

[PR #47 跟踪评论](https://github.com/hzhq1255/kubenav/pull/47#issuecomment-8216734642)。复查 `d7f0da0` 时发现会话内再次调用 `shell` 的通知短写从退出 0 变成 1，且诊断误报操作失败。`bf8acd4` 修正此 P1，独立复核通过。以下证据补充原验收，完整工作流结果见跟踪评论。

| 子项（按清单顺序） | 验证结果 |
| --- | --- |
| K01 断管与通知 | `compare_cli.py` 重跑 442/442，含 26 组管道对照。`TestShellSwitchInPlace` 修复前 6 个中英文断言失败，修复后均通过：无错误短写退出 0，显式错误含 `io.ErrShortWrite` 退出 1，诊断确认已生效；均只写一次，回读为目标命名空间。 |
| K02 字段与子进程 | `controls`、`child` 核对替换字符、JSON/YAML、双流和退出 37。`TestDedicatedProtocolWriteFailures` 在旧版导出副本和候选核对退出码、写入次数；私有错误不外泄仅对候选断言。元数据和补全继续枚举，Schema 与 `__kn_env select` 只在显式写错时退出 1。 |
| K02 替代 Printer | `TestAlternativeMachinePrinter`、`TestListPrinterReceivesOnlySelectedModel`、`TestCurrentPrinterFailureDoesNotRepeatRead` 核对投影、未选模型和单次读取；`formats`、`protocols` 对照非法格式、帮助和补全。 |
| K02 选择与精确查询 | `TestShowCancellationSkipsPrinter`、`TestMachineShowStopsAtExactLookup`、`TestMachinePrinterDoesNotRepeatObservation`、`TestListMachineOutputEmptyAndInvalid` 核对取消、空数组和观察次数。 |
| K03 菜单与接管 | `TestIncompleteMenuDoesNotReadAnswer` 首错后保留答案，默认入口不变。将 `baseline_test.go.txt` 复制到 `d7f0da0` 导出副本的 `tests/integration`，`TestBaselineAdoption` 的 `rm`、`use` 五个分支均通过，复核摘要、配置文件、默认入口及剩余输入。 |
| K03 终端与重绘 | `native-picker`、`tui-shared`、`fake-ssh` 及 `TestCLIImportPathBlockedOutputCancels`、`TestTUISSHScreenHandoff`、`TestTUIDirectoryResponsiveFocusAndEffectiveContext` 覆盖真实 PTY 和模拟终端。 |
| K05 组合失败 | `TestSSHControlFailure`、`TestOpenCancellationKeepsCleanupCause`、`TestTUISSHImportCancellationStopsRead`、`TestSSHSelectionAndOpenFailureReleaseControl`、`TestTUISSHRestoreFailureStopsAfterCleanup` 分阶段核对。另见 `TestImportStopsBeforePreview`、`TestDiagnosticWriteFailurePreservesStatus`、`TestShellReturnBeforeCleanupFailure`、`TestRestoreSuccessVisibleAfterReloadFailure`。 |
| K05 错误身份 | `TestCLISafeDiagnostics` 与 `TestTaskSafeDiagnostics` 使用同一组 `DiagnosticCases`，覆盖同文匿名错误、合法包装、外层选择和私有原因。 |
| K09 异常配置 | `problems` 64 组原路径对照通过，含缺失、权限、损坏及失效引用，保留旧版机器字段。 |
| K09 SSH 隔离 | `TestTUISSHCancelDuringContextSelection` 在上下文选择及取消后检查模拟认证、读取 stderr 和远端内容；`TestSSHImportResolvesRemoteFilesAndPreservesOldEntryOnFailure` 核对 CLI、JSON/YAML 和读取日志。`TestSSHReadRejectsOversizeOutput`、`TestSSHControlProbeFailure` 验证超限和超时。仅使用合成数据。 |
| K10 包边界 | `test_dependency_gate` 正反例、45 包依赖检查及 `TestPrinterIsolation` 通过，机器编码函数只接收 writer、公开投影和格式。 |

### I 批候选验收

[草稿 PR #47](https://github.com/hzhq1255/kubenav/pull/47) 的候选 `08e7ab4`，基线 `v0.6.1`（`a275770`）。[Actions 52719206987](https://github.com/hzhq1255/kubenav/actions/runs/52719206987) 检出合并提交 `b3a9b56`，已核对双亲及 Git 树 `e0837be` 与候选一致。质量报告 `quality-ci-52719206987-1`：历史需求 10/10、验收 13/13、E2E 15/15。四平台归档构建、Linux amd64 冒烟、离线测试、Race、安全扫描和 benchmark 通过。未在其他三个平台运行全部归档，未做发布放行。

综合覆盖率 93.48%，比工作流基线 93.42% 高 0.06 个百分点，比冻结记录 93.44% 高 0.04 个百分点。Go 91.98%，存储 87.03%。E2E 语句覆盖率 74.63%，与冻结记录持平，低于目标 75%；变更块 92.80% 通过 CI 的 90% 目标，低于本版 95% 目标。保留这两项差距，场景通过率与语句覆盖率分开计算。

以下按候选测试断言记录，未涉及输入或写入的纯函数和静态检查不适用输入余量和持久化断言。

| 编号 | 证据与实测结果 |
| --- | --- |
| K01 | `TestOutputInterrupted`、`TestHelpFailureIsLocalToDispatch` 及上述两项提交后短写回归：首错停止写入，帮助退出 0，提交后显示失败退出 1，保留已写状态。 |
| K02 | 下述 442 组对照和四命令 Printer 测试：双流、格式矩阵、机器字节、输入余量与子进程状态符合基线及已登记例外，未重复查询。 |
| K03 | `TestIncompleteMenuDoesNotReadAnswer`、`TestImportShortWriteStages`、`TestNamespaceMenuAndResultShortWrite`、`TestConfirmRejectsIncompletePromptOrAnswer`：提示失败后不再取依赖答案或提交；保留预读、此前摘要接管。 |
| K04 | `TestMachineBatchSeparatesResultsAndDiagnostics`、`TestProbeDiagnosticLines`、`TestDiagnosticWriteFailurePreservesStatus`：结果与有序诊断分流，stderr 失败保留主状态。 |
| K05 | `TestCLISafeDiagnostics`、`TestTaskSafeDiagnostics`、`TestOpenCancellationKeepsCleanupCause`、`TestExitCodePreservesErrorIdentity`、`TestShellReturnBeforeCleanupFailure`：保留主状态、清理身份及安全回退。 |
| K06 | `TestNamespaceValidationError`、`TestNamespaceInvalidNameLocalized`：动态名称及长度错误按原因翻译，原始名称作为参数。 |
| K07 | 78 处调用迁移，`TestHeadingTranslations`、`TestProbeStatusTranslationsCanFilterHistory` 及 `check-io` 覆盖语境、别名和旧调用禁用。 |
| K08 | `TestPickerLayoutsAndStyles`、`TestSchemaHelpWidths`、`TestCLIEmptyListAndFlowRouting`、`TestShellFeedback` 及协议对照覆盖不同列宽、中文、空值、颜色和终端条件，译文集中在 `zh.go`。 |
| K09 | `TestChineseDomainFailures`、CLI/TUI 安全诊断及异常配置、控制字符对照：私有标记不外泄，保留原机器字段。 |
| K10 | 45 包依赖检查、`tests/test_quality.py`、`tests/_checkio` 正反例通过。 |
| K11 | `TestChineseTUILocalizesWorkflowAndPreservesData`、`TestTUIEmptyLibraryAndUndersizedConfirm`、`TestTUICancelFooterRespectsFocusAndWidth`、`TestTaskSafeDiagnostics` 与 `tui-shared` 覆盖全屏操作、空库、缩放、取消和失败提示。 |
| K12 | `TestSSHContextMenuInputHandoff`、`TestTUISSHScreenHandoff`、`TestTUISSHRestoreFailureStopsAfterCleanup`、`TestMetadataFormEOFWhileSearchingEmptySuggestions` 及控制台路径补全测试、`native-picker`、`fake-ssh` 通过。SSH 使用模拟依赖。 |
| K13 | `TestLanguagePreservesSelectionAndChildStreams`、`TestChineseCLIWorkflowLeavesScriptDataUntranslated` 及跨版本对照：选择、余量、提交、机器数据和子进程双流一致。 |
| K14 | `TestLanguageSelection`、`TestStartupLanguageFallback`、`TestSessionTranslations`、Race 与译表门禁覆盖语言优先级、无效设置、第三语言样例、并发和回退。 |

另用 `compare_cli.py` 的 `Comparison` 临时夹具在 darwin/arm64 对 `v0.6.1` 和 `08e7ab4` 双向实测。分别由一版 `backup`、另一版在空 HOME 中 `restore`，两次均保留 ID 和配置文件字节，未设全局默认。再由一版 `run demo`，在子进程用另一版执行 `ns isolated` 和 `current --get-namespace`，两次均读取 `isolated`、退出 0，退出后副本已删除，原库 `ls -o json` 与配置文件字节未变。这四次独立验证未计入 442 组。

`v0.6.1` 与 `1d3f682` 相同源码树的二进制对照：`compare_cli.py` 共 442 组通过，含准备与切换 14、协议 112、格式 208、异常配置 64、断管 26、子进程 4、控制字符 14。环境为 darwin/arm64、Go 1.26.12。短写用独立的进程内注入验证，真实断管另行比较信号。

错误身份和命名空间校验见 `5a20111`，输出与交互集成见 `a52e0f8`，语言包迁移见 `c6ec6ef`，检查器与跨版本脚本见 `2ced970`。共 45 个包通过依赖检查；`make check-io`、定向诊断与交互测试、61 页文档校验、Skill L1/L2 校验通过。Skill 同步菜单、提交后提示和截断输出处理；没有执行模型行为评测或分发。开发评审 P0/P1 已清零，工作流和发布结论分别记录。
