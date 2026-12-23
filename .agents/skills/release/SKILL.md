---
name: release
description: KubeNav 仓库发版流程。准备版本、检查能否发版、核对发布门禁、创建或推送版本标签、验收 GitHub Release 时使用，包含补丁版本。普通 CLI 安装和使用问题由 kubenav 处理。
---

# KubeNav 发布

先读[版本与发布](../../../docs/release.md)。预检默认只读；分别确认提交、推送和发布的授权范围。推送标签会触发正式发布。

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

## 逐项放行

1. 按 [docs-maintenance](../docs-maintenance/SKILL.md) 和[知识库同步门禁](../../../docs/release.md#知识库同步门禁)核对契约、索引和工作流，执行文档校验。
2. 按 [Skill 同步门禁](../../../docs/release.md#skill-同步门禁)逐项核对正文、引用和评测场景，执行[评测流程](../../../skills/kubenav/TESTING.md)中适用的检查。分别记录 Docs 和 Skill 的更新路径或无需修改的原因。
3. 按 [quality-engineering](../quality-engineering/SKILL.md) 汇总证据，对照[测试规范](../../../docs/testing.md)核对平台矩阵、完整 E2E、兼容性、扫描结果及覆盖率告警。查阅工作项的[架构评审](../architecture-review/SKILL.md)和复审结论，确认 P0/P1 清零。
4. 核对本地干净的 `main`、远端 `main` 和成功的 main CI 指向同一候选 SHA。确认本地和远端均无目标标签。候选发生变化时重新核对差异与检查证据。
5. 执行 [PR 审阅门禁](../../../docs/release.md#pr-审阅门禁)。逐个列出发布范围内关联 PR 的本地证据、审阅提交、复核结论和未解决讨论数。过时但未解决的讨论也阻断；无法完整核对时停止。

先报告「可发布 / 阻断」、版本、范围、各项证据和缺口。任一必检项失败或未验证就停止；仅预检时到此结束。

## 发布与验收

在已获授权且门禁通过后，按[发布流程](../../../docs/release.md#发布流程)在核实的 SHA 上创建附注标签，只推送该标签。检查工作流、标签指向和发布说明，下载四份归档并逐一核验 `checksums.txt`。报告发布链接和实际验证结果。失败时保留现场，禁止移动标签或覆盖已发布产物。
