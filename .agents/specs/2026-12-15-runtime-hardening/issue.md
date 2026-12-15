# 运行时加固与知识库一致性

- ID：`2026-12-15-runtime-hardening`
- 状态：0.3.1 本地验证阶段；退出 kube-ps1 主动集成已排入 0.4.0
- 目标版本：优先 `0.3.1` 修复版；新增能力留到 `0.4.0` / `0.5.0`
- 关联：[Plan](plan.md)、[Task](task.md)、[版本与发布](../../../docs/release.md#知识库同步门禁)。

## 背景

优化 `skills/kubenav` 和插件时暴露出一组插件安全、提示符性能、`current` 语义、技能文档和发布工程问题。核心原则是：**修复和文档同步走 patch；新增选项、机器输出模式或行为扩展走 minor。**

## 范围

| 范围 | 内容 |
| --- | --- |
| A. `kubenav.plugin.zsh` | 输出校验、死代码、静默失败、`KUBE_PS1_*` 作用域、提示符性能、`-e` 对称操作 |
| B. Go 二进制 | `current` 语义、子命令帮助、`-e` 文档、选择器/TUI 收尾、`show -o`、机器输出扩展、修复/路径缺口 |
| C. 技能与文档 | `skills/kubenav`、README、`docs/reference`、`docs/guides` |
| D. 测试与发布 | 发布 diff 报告、tmux E2E、docs-maintenance evals、语义校验边界 |

## 版本拆分

- **0.3.1 patch**：不新增命令/选项/机器输出模式，只修错误、性能、内部结构、文档和测试；必要时修正误导性的 `current` 人读字段。
- **0.4.0 minor**：`--unset`、`show -o json/yaml`、`current -o json`、放宽选项顺序等新增能力。
- **0.5.0 minor**：受管 YAML 修复、路径解析、导入体验和真实环境验证。

## 非目标

- 不把新增 CLI 选项或机器输出模式放进 patch。
- 不改变库格式、备份 v1、`__complete`、`current --prompt` 的现有字节协议。
- 不重写 TUI 框架。
- 不在本工作项内完成 0.5 的恢复/路径功能。

## 验收

- P0 插件路径有输出校验和回归测试。
- P1 插件死代码、静默失败、变量污染和提示符性能有可验证修复。
- `current` 若扩展人读语义，不引入新的稳定机器格式；技能、README、契约同步。
- 新增能力明确留在 0.4.0，不混入 0.3.1。
- PR 通过 Go、race、zsh、tmux E2E、文档和边界检查；P0/P1 清零。
