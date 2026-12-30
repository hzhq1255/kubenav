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

`v0.6.1` 与 `1d3f682` 相同源码树的二进制对照：`compare_cli.py` 共 442 组通过，含准备与切换 14、协议 112、格式 208、异常配置 64、断管 26、子进程 4、控制字符 14。环境为 darwin/arm64、Go 1.26.12。短写用独立的进程内注入验证，真实断管另行比较信号。

错误身份和命名空间校验见 `5a20111`，输出与交互集成见 `a52e0f8`，语言包迁移见 `c6ec6ef`，检查器与跨版本脚本见 `2ced970`。共 45 个包通过依赖检查；`make check-io`、定向诊断与交互测试、61 页文档校验、Skill L1/L2 校验通过。Skill 同步菜单、提交后提示和截断输出处理；没有执行模型行为评测或分发。开发评审 P0/P1 已清零，工作流和发布结论分别记录。
