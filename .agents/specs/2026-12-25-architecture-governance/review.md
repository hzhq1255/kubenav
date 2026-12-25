# 架构治理首次评估

> 版本重排后，以下结果对应原混合工作区。`0.5.2` 仅提取 [G01–G03](plan.md)，其余转入 [0.6.0](../2026-12-25-terminal-boundaries/task.md)。两版均须绑定各自候选重新验收。

基准：`fix/selector-visual-baseline@8452ee9` 及当时的选择器和知识库工作区。全库结论：**阻断**。以下三项均为既有问题，未发现选择器改动引入新的 P0/P1。评审分级沿用 `architecture-review`，修复前按同一优先批次处理。

## 首轮阻断项（修复复核见文末）

| 级别 | 事实与复现 | 关闭条件 |
| --- | --- | --- |
| P0 | `internal/commands/activation/remove.go:51` 将带路径的 Server 交给删除预览。在临时库中导入含合成路径标记的 URL，CLI 取消和全局默认阻断时均可见标记。TUI 在 `internal/terminal/tui_preview.go:298` 直接展示同一字段，仅静态核对。 | 用例预览只提供协议、主机和端口。CLI/TUI 正常、取消和阻断场景均不泄露路径，取消和拒绝不改变原件。见[安全与数据边界](../../../docs/coding-rules.md)。 |
| P1 | `internal/terminal/remove.go:20`、`backup.go:39`、`catalog.go:286` 未拦截部分预览写入失败。用 `failPreviewAt` 分别让 `API Server`、`Target library`、`Edit preview` 单次输出失败，三个入口仍消费 `y`、返回 0，实际删除文件、创建恢复目录、修改名称。 | 完整预览失败时退出 1，不进入确认、不提交，检查文件与目录状态。见[用例与界面](../../../docs/architecture.md#用例与界面)。 |
| P1 | `internal/commands/activation/namespace.go:131-138` 在非会话路径组合两次读取结果。用 `activeFixture` 和 `afterLoad` 在 `CurrentBound` 后替换同路径、同 context 的 API 地址，`activeManaged` 返回旧地址和新摘要，`SwitchSelected` 成功修改了新配置。 | 拒绝混合快照，覆盖候选生成期间和确认前两种变化，保留直接 `ns NAME` 的语义。见[命名空间契约](../../../docs/modules/commands/activation/ns.md)。 |

首次复现使用临时源码副本与合成配置，未访问真实环境。临时注入测试已清理。发布时按[治理门禁](../../../docs/release.md#架构治理门禁)核对实际候选。

## 0.5.2 本地修复验证

`fix/0.5.2-architecture-governance` 工作区，尚未提交。以下回归在修复前均失败，修复后通过：

- G01：`TestRemovalPreviewOmitsServerPath` 覆盖 CLI 和 TUI 文档渲染，允许和阻断时均保留来源、隐藏路径，取消及拒绝后原件摘要不变。
- G02：`TestWriteRequiresCompletePreview` 分别在 `rm`、`edit`、`restore` 注入一次输出失败，退出 1，确认输入未读，目录、原件和恢复目标未发生预期外写入。
- G03：`TestNamespaceRejectsMixedSnapshot` 通过 `afterLoad` 替换同路径配置。在线和本地候选均拒绝混合快照，保留外部编辑。直接指定名称和会话副本沿用既有路径。

`make test`、`make race`、`make coverage` 通过；E2E 批次 `batch-20261225T050701Z-ihccqt8j` 共 15 项通过。综合覆盖率 91.23%，对 `v0.5.1` 的变更块覆盖率 98.91%；无同条件历史覆盖率基线。E2E 单独覆盖率 72.50%，低于 75% 目标，高于 70% 下限。安全扫描器未就绪。上述记录仅供复核，待绑定修复提交、独立评审与发布验证后关闭。

## G04–G07 后的工作区复核

相对 `v0.5.1`，用临时 Git 索引计入未跟踪源码，估算涉及 5 个生产包、27 个生产文件，新增 1,449 行、删除 1,383 行，三项规模阈值均命中。尚无候选 SHA，结论为「进入治理」。[专项方案](plan.md)列出了保留联动的原因和失败回退边界。

- `importconfig` 与 `terminal` 同步调整提交结果。新增和刷新 ID 取自 `Apply` 的变更集，事务返回错误时不给出成功 ID；跳过、不相关的并发写入均不参与定位。TUI 只在正常重载时读取目录。`probe`、`activation` 分别提供明确的错误值，终端仅展示本地化固定诊断。
- `kube` 复用连接准备逻辑，外部认证检查先于客户端构造，网络请求仍由各调用方管理。`default.go`、`tui_catalog.go`、`tui_task.go` 中迁出的函数块已逐段与 `8452ee9` 对照，内容一致。依赖方向检查覆盖 13 包，未改变事务和默认锁顺序。
- `make check`、`make test`、`make race`、`make coverage` 通过。`batch-20261225T053354Z-3r1a20m3` 的 15 项 E2E 全部通过。用 `v0.5.1` 源码和工作区分别构建，读取同一合成库，`ls` JSON/YAML、`show/current` JSON、四个 Schema、提示符、补全、命令元数据和 `path` 共 12 组 stdout、stderr、退出码相同。
- 含未跟踪源码的变更块覆盖率 94.69%，综合 91.33%，较 G01–G03 后同条件本机结果增加 0.10 个百分点，此对照不代替主线覆盖率基线。E2E 单项 72.49%，仍低于 75% 目标；未覆盖语句主要集中于存储事务、选择器与 SSH 控制。输出故障、事务返回错误和快照竞争由单测定点注入。

未提交、未做独立复审和正式放行。安全扫描、Skill 模型行为评测和候选 CI 尚无通过证据。

## 共享包与库内整理后的工作区复核

相对 `v0.5.1`，临时索引计入未跟踪源码后为 8 个生产包、58 个文件、增加 3,070 行、删除 2,900 行。新增 `render`、`locale`、`protocol`，项目共 16 个 Go 包。`library` 的 `store.go` 和 `transaction.go` 拆分前后对照了 56 个函数块，内容一致。[后续领域与接入层重组](../2026-12-25-terminal-boundaries/plan.md)尚未实施，不在本次验证范围内。

`make check`、`make test`、`make race` 通过。首次覆盖率运行中 `TestTUISSHCancelDuringContextSelection` 等待模拟 SSH 上下文选择超时，未调整时限，单独重跑 `make coverage` 通过，E2E 批次 `batch-20261225T055336Z-trdeamjq` 15/15。综合 91.32%，较上一阶段本机下降 0.01 个百分点；变更块 94.39%，E2E 单项 72.49%，仍低于 75% 目标。英文与中文环境分别对照本轮拆分前后 16 组输出，其中 12 组机器输出同时与 `v0.5.1` 对照，标准流和退出码一致。以上均为本地证据，尚未正式放行。

## 拆分前工作分支提交复核

基准 `8452ee9`，范围为本次完整暂存内容。按当前暂存路径重新核对，相对 `v0.5.1` 涉及 9 个生产包、63 个生产文件路径。前文为阶段记录，以本次统计为准。

本地复核结论：**有条件通过**，原三项阻断在此工作快照中已修复，未发现剩余 P0/P1。`activation/remove.go:51` 只向预览传入来源；`terminal/remove.go:23`、`catalog.go:295`、`backup.go:42` 在确认前检查输出；`activation/effective.go:63` 在生成候选时对照实际内容。提交前重新运行三项回归、`TestNamespaceSelectionRejectsChangedContent` 和 `make check` 均通过。

P2：保留 SSH 模拟交互超时及 E2E 覆盖率告警供独立候选复测。仅保存工作分支；分版后的独立架构复审、安全扫描、Skill 行为评测与候选 CI 仍待完成。
