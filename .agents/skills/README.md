# 仓库开发技能

这些技能服务于 KubeNav 本身的开发流程，不面向 kubenav 的终端用户。

| 技能 | 用途 | 何时用 |
| --- | --- | --- |
| [architecture-review](architecture-review/SKILL.md) | 以维护者视角评审改动，按 P0/P1 阻断 | 功能、修复或重构完成后，提交/PR 前 |
| [docs-maintenance](docs-maintenance/SKILL.md) | 维护 `docs/` 的契约页与场景手册，校验索引和链接 | 行为变化后、补写文档、审计文档漂移 |
| [skill-eval](skill-eval/SKILL.md) | 校验版本化评测集与运行清单、组织独立评分 | 评测 `skills/kubenav` 或比较技能版本 |

## 交付顺序

1. 实现并验证行为。
2. 按 `architecture-review` 评审；P0/P1 清零。
3. 按 `docs-maintenance` 同步 [`docs/reference`](../../docs/reference/README.md) 与 [`docs/guides`](../../docs/guides/README.md)。
4. 更新 `CHANGELOG.md` 的 `[Unreleased]`，再提交。

评审与文档维护默认只读或只改文档；修复代码需要单独授权。

## 评测

开发技能保留各自已有的 `evals/` 和历史归档。面向用户的 `skills/kubenav` 按[分层评测流程](../../skills/kubenav/TESTING.md)执行，新运行产物放在仓库根 `workspace/kubenav/`。
