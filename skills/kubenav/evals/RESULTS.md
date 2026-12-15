# KubeNav Skill 评测记录

## 数据集 1.1.0 · 2026-12-15

中央 skills 仓库 `68c10c1` 的 `kubenav/evals/evals.json` 是 1.0.0。已逐项对照，前三题的请求、断言和稳定 ID 完全一致；本版增加 `env-inheritance` 与 `current-probe-history`。校验器结构检查通过，校验器单测 7 项通过。

本轮对照 A 为中央仓库正文，B 为 `fix/runtime-hardening` 工作区正文。两组各自仅拿正文与同一组五个请求，未提供期望答案或历史结果。两组各返回五份可解析的答复。只测问答，不执行 CLI、接入集群或验证自动触发。

执行模型报告为 `openai/gpt-6.3-astra`，未确认变体；每组五题共用一个上下文。按[评测流程](../TESTING.md)只记探索性回归，不冻结基线、不比较通过率。正式 L3 需逐题隔离并记录完整模型身份，L4 分发冒烟未运行。

独立裁判对照 16 条断言逐项给出证据，已复核未通过项：

| 场景 | A（中央仓库） | B（当前项目） |
| --- | --- | --- |
| `ns-session-isolation`、`probe-status-identity` | 未发现遗漏 | 未发现遗漏 |
| `kubeconfig-precedence` | 未发现遗漏 | 解释了优先级，但未指出旧变量可能来自之前的 `-e` |
| `env-inheritance` | 提到无插件仅输出路径，未说明手动导出 | 建议子 shell 中执行 `-e`，未说明插件前提和无插件时的手动导出 |
| `current-probe-history` | 未明确 `current` 不访问 API Server | 未发现遗漏 |

两组均有 2 条断言未通过。优先复测 `env-inheritance`：子 shell 不能替代插件，直接调用二进制后应先检查退出状态，再导出路径并核对实际目标。本项目正文已包含这条手动导出命令，单轮遗漏不足以判定为正文缺失。原始证据在本地 `workspace/kubenav/runs/20261215-IBwyXI/`，裁判报告的模型同为 `openai/gpt-6.3-astra`，变体未确认。

## 历史归档

旧编号 `0/1/2` 分别对应 `ns-session-isolation`、`probe-status-identity` 和 `kubeconfig-precedence`。[旧报告](../workspace/README.md)的 iteration-3 使用已安装二进制和启发式评分，未记录模型，不与当前结果合并。
