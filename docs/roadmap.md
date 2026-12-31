# KubeNav 路线图

> 核对基准：2026-12-31 / [v0.6.2](https://github.com/hzhq1255/kubenav/releases/tag/v0.6.2) 与 [GitHub Issues](https://github.com/hzhq1255/kubenav/issues)。

`v0.6.2` 已交付输出、错误诊断与国际化治理。下一步先解决探测结果误读和 SSH 异常处理，再评估版本自报告与自动化输出。过去各版的范围、取舍和验收见[历史版本规划](roadmap/history.md)。

0.6.3 的开发范围见[验收单 #50](https://github.com/hzhq1255/kubenav/issues/50)，0.7.0 仍在评估。两个里程碑均未确定发布日期。

## [0.6.3](https://github.com/hzhq1255/kubenav/milestone/1) · 修复与交互体验（PATCH）

保持现有命令参数、机器字段、退出语义和存储格式。本版处理以下三项：

| Issue | 目标 | 核对重点 |
| --- | --- | --- |
| [#40](https://github.com/hzhq1255/kubenav/issues/40) 探测提示 | 区分 API Server 可用性和身份是否已确认 | 接口不支持、认证失败和超时分别说明；保留现有判定，避免仅凭 404 推断集群版本 |
| [#48](https://github.com/hzhq1255/kubenav/issues/48) SSH 组合失败 | 同时保留建连、恢复前台和清理失败的原因 | 保持主错误与取消状态，次要原因不进入公开文案；复核刷新取消路径 |
| [#49](https://github.com/hzhq1255/kubenav/issues/49) SSH 认证双流测试 | 补测模拟认证进程直接写入应用标准流的情况 | 检查 stdout、stderr、终端恢复和进程回收；使用合成标记，不接触真实凭据 |

留待后续评估：[选择器三项 P3](../.agents/specs/2026-12-15-selector-fixes/review.md)（搜索态输入字面 `?`、配置无效列标签、60/80 列摘要行数）和备份校验、恢复失败提示。新增演练命令按 MINOR 处理。

## [0.7.0](https://github.com/hzhq1255/kubenav/milestone/2) · 版本识别、探测时间与自动化输出（MINOR）

| Issue | 已有能力与缺口 | 候选范围 |
| --- | --- | --- |
| [#42](https://github.com/hzhq1255/kubenav/issues/42) 版本自报告 | 当前二进制缺少版本查询入口 | 评估 `version` 和 `--version`，离线展示版本、提交和构建信息；区分开发构建与正式归档 |
| [#43](https://github.com/hzhq1255/kubenav/issues/43) 探测时间 | `show` 详情已显示上次时间，`ls`、`show` 的 JSON/YAML 已有 `probe.time` | 人读 `ls` 标明历史结果距今多久，`probe` 标明本次时间；核对未探测、过期和窄屏展示 |
| [#41](https://github.com/hzhq1255/kubenav/issues/41) 节点 IP 反查 | 普通 `ls` 只查询本地目录 | **仅评估设计**。先明确显式联网、Node 读取权限、超时、缓存时效与同 IP 多候选；不自动绑定或切换 |

其余候选按以下顺序评估：

1. `ls` 排序与额外视图。保持默认顺序，明确筛选、排序与空值的关系。
2. `custom-columns`、`jsonpath`、`go-template`。逐种评估字段范围、表达式限制和失败语义，复用[公开投影](reference/modules/protocol.md)与[输出检查](reference/modules/cli-output.md)。
3. 上次身份检查结果的离线筛选。现有 `ls --status` 按历史服务状态筛选；新增记录前先验证旧库、备份和机器输出兼容性。

## 后续候选（未排期）

- **环境发现**：根据 #41 的评估结论决定是否实现节点地址反查与映射刷新。区分节点、负载均衡、门户和 API 地址。
- **多 Context**：从合并的 `KUBECONFIG` 导入、聚合导出多个受管条目。先定义冲突处理，保留[拆分导入](reference/cli/import.md)、[多路径读取](reference/cli/current.md)及单 Context 副本。
- **备份与恢复**：评估恢复演练和归档格式演进。当前[普通备份](reference/cli/backup.md)已使用 v2 归档；若用 `entries.json` 替换 SQLite 快照，需另定版本并验证迁移、旧样例及回退。备份加密单独评估。
- **批量与终端交互**：改进批量操作的范围预览、引用阻断提示，评估更多批量操作、主题和跨平台终端能力。仅在表单或异步任务复杂度明显上升时评估 TUI 框架替换。

## 版本与验收规则

- 在 `0.x` 阶段，兼容修复提升 PATCH，新增功能和不兼容变更提升 MINOR。按[发布策略](release.md#发布策略)和[测试规范](testing.md#补丁追加检查)确定验证范围。
- 每版以 8–10 项独立交付为宜，最多 10 项，不为凑数扩充范围。测试、文档和发布检查随功能交付，不单独计数。
- 冻结前按 Issue 澄清问题；冻结后在 `.agents/specs/` 保存验收标准、证据和回退方案，用一张版本跟踪单关联各项。未完成的独立问题保留各自的 Issue。
- P0/P1、必要的真实环境验证或跨版本兼容检查未通过时推迟发布。真实 SSH、集群探测和迁移演练需另行确认环境与授权。

当前行为见[规格契约](reference/README.md)、[场景手册](guides/README.md)与[终端界面设计](design.md)。
