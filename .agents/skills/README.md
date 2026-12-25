# 仓库开发技能

这些技能服务于 KubeNav 本身的开发流程，不面向 kubenav 的终端用户。

| 技能 | 用途 | 何时用 |
| --- | --- | --- |
| [quality-engineering](quality-engineering/SKILL.md) | 选择验证范围、定位失败、汇总证据 | 开发验证、CI 排障和交付前 |
| [architecture-review](architecture-review/SKILL.md) | 以维护者视角评审改动，按 P0/P1 阻断 | 功能、修复或重构完成后，提交/PR 前 |
| [architecture-governance](architecture-governance/SKILL.md) | 评估版本改动面、职责和安全边界，决定是否启动专项治理 | 每次发布预检（含补丁）、领域拆分与架构治理时 |
| [docs-maintenance](docs-maintenance/SKILL.md) | 维护 `docs/` 的契约页与场景手册，校验索引和链接 | 行为变化后、补写文档、审计文档漂移 |
| [skill-eval](skill-eval/SKILL.md) | 校验版本化评测集与运行清单、组织独立评分 | 评测 `skills/kubenav` 或比较技能版本 |
| [release](release/SKILL.md) | 核对 Docs、Skill、测试、评审和候选提交，验证发布产物 | 发版预检、打标签、发布与验收 |

## 交付顺序

1. 按 `quality-engineering` 选定证据并验证行为。外部 `verification-planning` 和 `skill-creator` 可辅助规划和评测，本地检查不依赖它们。
2. 按 `architecture-review` 评审；P0/P1 清零。
3. 按 `docs-maintenance` 同步 [`docs/modules`](../../docs/modules/README.md) 与 [`docs/guides`](../../docs/guides/README.md)。
4. 同步受影响的 `skills/kubenav/` 说明和评测，更新 `CHANGELOG.md` 的 `[Unreleased]`，再按授权提交。
5. 发版时由 `release` 调用 `architecture-governance` 评估整个版本，完成适用的治理后再核对其余门禁。

评审与文档维护默认只读或只改文档；修复代码需要单独授权。

## 评测

开发技能保留各自已有的 `evals/` 和历史归档。面向用户的 `skills/kubenav` 按[分层评测流程](../../skills/kubenav/TESTING.md)执行，新运行产物放在仓库根 `workspace/kubenav/`。

`make check` 扫描两个技能目录。`architecture-review` 和 `docs-maintenance` 的 1.0.0 数据集用 `legacy_id` 关联原数字编号，旧记录保留；断言更新后不跨版本比较分数。`skill-eval` 用校验器单测验证。
