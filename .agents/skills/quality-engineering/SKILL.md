---
name: quality-engineering
description: 在 KubeNav 仓库选择开发验证范围、执行本地质量检查、追查 CI 失败或性能和覆盖率回退、汇总交付证据时使用。版本放行交给 release。
---

# 开发质量检查

先读[测试规范](../../../docs/testing.md)和[执行指南](../../../tests/README.md)。用 `git status -sb`、`git diff --stat`、`git diff --cached --stat` 确定范围和未跟踪文件。分支评审还要核对目标分支到候选 SHA 的差异。列出要证明的行为、失败后状态和最小证据。

按[变更完整性](../../../docs/coding-rules.md#变更完整性)从契约和实际调用方检查验证范围。把允许变化和保留项分别对应到用例：修改前保留复现或对照证据，修改后检查目标效果和未授权的副作用。已有工作项时按验收编号关联命令、基线和候选、结果及缺口。原型演示、文档检查和生产行为验证分别记录。

下表列出开发验证入口。发布时按[发布策略](../../../docs/release.md#发布策略)选择必检项，PATCH 按[实际影响](../../../docs/testing.md#补丁追加检查)选择专项或完整套件。

共享判断按[复用检查](../../../docs/coding-rules.md#复用检查)核对受影响入口。以同一组输入验证共同结果；保留差异需要分别记录契约依据和预期。不能以单个入口测试通过代替跨入口对照。

| 变更 | 验证入口 |
| --- | --- |
| 文档、开发流程、Skill | `make check`；按[Skill 同步门禁](../../../docs/release.md#skill-同步门禁)分别核对用户使用与项目维护 Skill。隔离实测受影响的操作示例，维护脚本和判定规则核对正常及失败场景。评测规则见 [skill-eval](../skill-eval/SKILL.md) |
| Go | `make check`、`make test`；并发或锁加 `make race` |
| CLI、zsh、会话、协议、存储 | `make e2e` 或 `make coverage`，核对历史样例和失败后的文件、摘要、退出码 |
| 依赖与扫描配置 | CI 强制执行 `make security`。本机按需用 `make tools-check` 核对版本，明确授权后才用 `make tools` 安装；未扫描不等于通过 |
| 性能敏感路径 | `make benchmark`，只比较同条件结果，记录不可比原因 |
| 完整本机验收 | `make verify` 不含安全扫描，复用已执行的检查；单独核实远端构建和安全门禁 |
| 查看同批质量报告 | `make report`，指定批次用 `QUALITY_BATCH`；不重跑测试，缺证据时不得放行。见[批次规则](../../../tests/README.md#需求追踪与质量报告) |

在仓库根执行，使用临时 HOME 和合成配置。不要为通过检查自动安装工具、读取真实凭据、删除旧记录或修改全局配置。缺外部规划 Skill 时直接按上述步骤及仓库规范执行。首次失败保留用例、条件和证据；先单项复现再跑关联检查，不能靠重试改写结论。

报告提交、工作区、检查入口、各项状态、批次或 CI 链接、告警及缺口。必检未执行和失败均阻断；数值告警按测试规范解释。触发[架构评审](../architecture-review/SKILL.md)时完成人工复核，按 [docs-maintenance](../docs-maintenance/SKILL.md) 同步文档。版本预检交给 [release](../release/SKILL.md)，检查本身不授权提交或发布。
