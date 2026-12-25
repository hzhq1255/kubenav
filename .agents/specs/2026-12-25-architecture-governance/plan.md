# 0.5.2 安全与一致性修复

发布对照基线 `v0.5.1`（`aa9f792`）。原工作分支 `fix/0.5.2-architecture-governance` 从 `8452ee9` 开始，含安全修复、交互调整和重构。以下是重新划定的版本范围，尚未提取独立候选。[原工作区评审](review.md)保留为排查依据。

## 本版范围与验收

| 项目 | 变化与边界 | 复核证据 |
| --- | --- | --- |
| G01 删除 | 用例只向预览提供 API 来源，原件保留真实路径 | `TestRemovalPreviewOmitsServerPath` |
| G02 确认 | CLI 完整写出后才读取确认，保持默认取消 | `TestWriteRequiresCompletePreview`、导入与修复预览失败测试 |
| G03 快照 | 本地和在线候选绑定相同配置，不改变直接指定名称和会话副本语义 | `TestNamespaceRejectsMixedSnapshot`、`TestNamespaceSelectionRejectsChangedContent` |
## 提取与放行顺序

- [ ] 先保全混合工作区，包括未跟踪源码和测试。记录补丁起点与上一正式标签之间的差异，单独核对工程规则变更。
- [ ] 从干净主线建立独立补丁候选，建议分支 `fix/0.5.2-security`。按行为提取 G01–G03 及必要回归、双语文案、命令契约、Skill 和更新日志。G03 适配补丁起点的生效配置实现，不依赖 G07 文件迁移。
- [ ] 对照 `v0.5.1` 检查完整差异。排除导入接口改写、包迁移、选择器改版及整套知识库搬迁。`CHANGELOG.md` 仅摘取本版三项，保留后续工作区中的选择器记录。
- [ ] 复现修复前失败和修复后通过，检查拒绝与取消后的库状态。按[发布策略](../../../docs/release.md#架构治理门禁)重做治理评估、独立架构与 PR 审阅、测试、竞态、E2E、覆盖率、历史协议对照、Skill、安全扫描及 CI。
- [ ] 在[评审记录](review.md)绑定实际候选 SHA 与独立证据，确认 P0/P1 清零。发布需另行授权；候选变化后重验受影响项。

## 已转入 0.6.0 的工作

下表保留原编号与回归入口，供[0.6.0 任务清单](../2026-12-25-terminal-boundaries/task.md)接续。混合工作区已有实现，不计入补丁验收。

| 原编号 | 变化与边界 | 复核证据 |
| --- | --- | --- |
| G04 导入 | 提交返回实际 ID，终端删除反推逻辑。`library` 继续负责原子写入 | `TestRefreshPreviewHidesServerPaths`、`TestImportPlanRejectsAStalePreviewWithoutWriting`、`TestImportResultRequiresSuccessfulTransaction`、`TestImportFocusWithHiddenAPIPath` |
| G05 网络 | 集中客户端安全准备，保留各请求时限与取消语义 | `TestProbeTransportFailuresAndNoExec`、`TestListNamespacesClassifiesFailures`、重定向及取消测试 |
| G06 终端 | 按布局、目录、任务拆文件；按错误身份展示固定诊断；缩窄会话能力 | `TestProbeDiagnosticUsesErrorIdentity`、`tui-shared`、`zsh-sessions-protocol` |
| G07 生效环境 | 分开默认入口、实际生效配置与切换协调；锁顺序、认领和引用规则保持不变 | `TestReadActiveRejectsRetargetedOrigin`、`TestConcurrentDefaultSwitch`、`namespace-switch` |
| G08 选择器 | 收紧短列并保持焦点、默认项和禁色辨识 | 四档视觉基线、`native-picker`、过期选择 E2E |
| G09 知识库 | 生产包与知识库映射，所有版本先评估治理范围 | 文档索引、依赖检查、治理阈值测试和历史版本回放 |

本版仍执行现行架构治理门禁。G09 的工具与文档迁移归入下一版，不豁免本版检查。提取后若某项修复依赖大范围重构，先停止冻结，重做最小实现并复核；不得遗漏阻断修复或回写用户配置。
