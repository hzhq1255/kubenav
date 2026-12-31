---
name: release
description: KubeNav 仓库发版流程。准备版本、检查能否发版、核对发布门禁、创建或推送版本标签、验收 GitHub Release 时使用，包含补丁版本。普通 CLI 安装和使用问题由 kubenav 处理。
---

# KubeNav 发布

先按[版本判定与发布策略](../../../docs/release.md#发布策略)选择流程。预检默认只读；分别确认提交、推送和发布的授权范围。推送标签会触发正式发布。

## 锁定范围

从仓库根运行：

```sh
git status --short --branch
git rev-parse HEAD
git describe --tags --abbrev=0 --match 'v[0-9]*'
```

核实基线是候选提交之前的正式发布标签。缺少标签、历史不全或基线不明时先查清。复盘已发布版本时显式指定前一版本和目标标签，避免拿目标与自身比较。

```sh
python3 .agents/skills/docs-maintenance/scripts/release_diff.py --from "$prev" --head "$candidate"
git diff --check "$prev".."$candidate"
```

`prev` 为核实的上一标签，`candidate` 为候选 SHA。未提交内容不在报告内。对照实际差异按兼容契约判定版本，核对 CHANGELOG 对应版本、日期、说明及迁移要求。

## 每个版本先评估架构治理

包括 PATCH。按 [architecture-governance](../architecture-governance/SKILL.md) 运行范围统计并核对职责和安全边界，报告基线、候选 SHA、命中项和结论。按[架构治理门禁](../../../docs/release.md#架构治理门禁)，只在「无需专项」或「治理完成」时继续逐项放行。证据不足或进入治理时暂停发布，不能用 CI 通过代替。基线或候选变化后重评。

## 逐项放行

1. 所有版本核对候选的单测和[文档核验](../docs-maintenance/SKILL.md)证据：`make test`、`python3 .agents/skills/docs-maintenance/scripts/check_docs.py`，并对照差异说明文档更新或无需修改的依据。
2. 所有 PATCH 按[补丁追加检查](../../../docs/testing.md#补丁追加检查)列出命中项及原因，逐项核验。无需默认等待整套 CI 或新建 PR。高风险、影响不明的补丁与 MINOR、MAJOR 均执行[严格流程](../../../docs/release.md#发布策略)。
3. 按所选范围调用 [quality-engineering](../quality-engineering/SKILL.md)，核对适用的[架构评审](../architecture-review/SKILL.md)与[PR 审阅](../../../docs/release.md#pr-审阅门禁)。严格流程核对全部门禁。逐个报告关联 PR 的审阅提交、复核结论及未解决讨论数。
   所有版本按[Skill 同步门禁](../../../docs/release.md#skill-同步门禁)复核整版差异，分别列出 `skills/kubenav/` 和 `.agents/skills/` 的同步与验证证据或无需修改的理由。门禁、脚本和模板变化也要检查；缺少必要同步或必检证据时阻断。
4. 核对本地干净的 `main` 和远端 `main` 指向候选 SHA，本地及远端均无目标标签。需要 CI 时验证对应提交和必需作业。候选变化后重新核对差异与证据。

先报告「可发布 / 阻断」、版本、范围、各项证据和缺口。任一必检项失败或未验证就停止；仅预检时到此结束。

## 发布与验收

在已获授权且门禁通过后，按[发布流程](../../../docs/release.md#发布流程)在核实的 SHA 上创建附注标签，只推送该标签。检查工作流、标签指向和发布说明，下载四份归档并逐一核验 `checksums.txt`。报告发布链接和实际验证结果。失败时保留现场，禁止移动标签或覆盖已发布产物。
