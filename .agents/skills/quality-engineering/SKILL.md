---
name: quality-engineering
description: 在 KubeNav 仓库选择开发验证范围、执行本地质量检查、追查 CI 失败或性能和覆盖率回退、汇总交付证据时使用。版本放行交给 release。
---

# 开发质量检查

先读[测试规范](../../../docs/testing.md)和[执行指南](../../../tests/README.md)。用 `git status -sb`、`git diff --stat`、`git diff --cached --stat` 确定范围和未跟踪文件。分支评审还要核对目标分支到候选 SHA 的差异。列出要证明的行为、失败后状态和最小证据。

| 变更 | 验证入口 |
| --- | --- |
| 文档、开发流程、Skill | `make check`，示例另做隔离实测；评测规则见 [skill-eval](../skill-eval/SKILL.md) |
| Go | `make check`、`make test`；并发或锁加 `make race` |
| CLI、zsh、会话、协议、存储 | `make e2e` 或 `make coverage`，核对历史样例和失败后的文件、摘要、退出码 |
| 依赖与扫描配置 | `make security`，核对新增和历史告警；扫描器缺失或异常须报告失败 |
| 性能敏感路径 | `make benchmark`，只比较同条件结果，记录不可比原因 |
| 完整本机验收 | `make verify`，复用其中已执行的检查；单独核实远端矩阵 |

在仓库根执行，使用临时 HOME 和合成配置。不要为通过检查自动安装工具、读取真实凭据、删除旧记录或修改全局配置。缺外部规划 Skill 时直接按上述步骤及仓库规范执行。首次失败保留用例、条件和证据；先单项复现再跑关联检查，不能靠重试改写结论。

报告提交、工作区、检查入口、各项状态、批次或 CI 链接、告警及缺口。必检未执行和失败均阻断；数值告警按测试规范解释。交付前按 [architecture-review](../architecture-review/SKILL.md) 人工评审，按 [docs-maintenance](../docs-maintenance/SKILL.md) 同步文档。版本预检交给 [release](../release/SKILL.md)，检查本身不授权提交或发布。
