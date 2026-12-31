# KubeNav 路线图

> 核对基准：2027-01-01 / [v0.6.3](https://github.com/hzhq1255/kubenav/releases/tag/v0.6.3) 与 [GitHub Issues](https://github.com/hzhq1255/kubenav/issues)。

`v0.6.3` 已交付探测提示与 SSH 异常处理修复。下一版聚焦交互式终端体验。过去各版的范围、取舍和验收见[历史版本规划](roadmap/history.md)。

## 0.7.0 · Aurora 交互界面专项（MINOR，[验收单 #62](https://github.com/hzhq1255/kubenav/issues/62)）

九轮本地验收完成，进入发布评审。`use`、`tui` 和 `ls` 改进了相似名称辨识；切换后可核对 API 来源和命名空间，独立会话可对照全局默认。导入最终确认明确提示回车取消。`current` 和 TUI 详情分组展示，快捷键帮助随窗口宽度切换栏数。大目录排版、缩放和焦点保持已做回归。详见[方案](../.agents/specs/2026-12-31-0.6.4-aurora/plan.md)和[本地验收记录](../.agents/specs/2026-12-31-0.6.4-aurora/issue.md#本地验收记录)。

[Aurora 后续反馈](#aurora-后续反馈未排期)、探测并发和新筛选能力另行评估。原定 0.7.0 的候选项随里程碑顺延至 0.8.0。

## [0.6.3](https://github.com/hzhq1255/kubenav/milestone/1) · 已发布（[验收单 #50](https://github.com/hzhq1255/kubenav/issues/50)）

保持现有命令参数、机器字段、退出语义和存储格式。本版处理以下三项：

| Issue | 目标 | 核对重点 |
| --- | --- | --- |
| [#40](https://github.com/hzhq1255/kubenav/issues/40) 探测提示 | 区分 API Server 可用性和身份是否已确认 | 接口不支持、认证失败和超时分别说明；保留现有判定，避免仅凭 404 推断集群版本 |
| [#48](https://github.com/hzhq1255/kubenav/issues/48) SSH 组合失败 | 同时保留建连、恢复前台和清理失败的原因 | 保持主错误与取消状态，次要原因不进入公开文案；复核刷新取消路径 |
| [#49](https://github.com/hzhq1255/kubenav/issues/49) SSH 认证双流测试 | 补测模拟认证进程直接写入应用标准流的情况 | 检查 stdout、stderr、终端恢复和进程回收；使用合成标记，不接触真实凭据 |

留待后续评估：[选择器三项 P3](../.agents/specs/2026-12-15-selector-fixes/review.md)（搜索态输入字面 `?`、配置无效列标签、60/80 列摘要行数）和备份校验、恢复失败提示。新增演练命令按 MINOR 处理。

## [0.8.0](https://github.com/hzhq1255/kubenav/milestone/2) · 版本识别、探测时间与自动化输出（MINOR）

| Issue | 已有能力与缺口 | 候选范围 |
| --- | --- | --- |
| [#42](https://github.com/hzhq1255/kubenav/issues/42) 版本自报告 | 当前二进制缺少版本查询入口 | 评估 `version` 和 `--version`，离线展示版本、提交和构建信息；区分开发构建与正式归档 |
| [#43](https://github.com/hzhq1255/kubenav/issues/43) 探测时间 | `show` 详情已显示上次时间，`ls`、`show` 的 JSON/YAML 已有 `probe.time` | 人读 `ls` 标明历史结果距今多久，`probe` 标明本次时间；核对未探测、过期和窄屏展示 |
| [#41](https://github.com/hzhq1255/kubenav/issues/41) 节点 IP 反查 | 普通 `ls` 只查询本地目录 | **仅评估设计**。先明确显式联网、Node 读取权限、超时、缓存时效与同 IP 多候选；不自动绑定或切换 |

其余候选按以下顺序评估：

1. `ls` 排序与额外视图。保持默认顺序，明确筛选、排序与空值的关系。
2. `custom-columns`、`jsonpath`、`go-template`。逐种评估字段范围、表达式限制和失败语义，复用[公开投影](reference/modules/protocol.md)与[输出检查](reference/modules/cli-output.md)。
3. 上次身份检查结果的离线筛选。现有 `ls --status` 按历史服务状态筛选；新增记录前先验证旧库、备份和机器输出兼容性。

## Aurora 后续反馈（未排期）

以下是建议的评估顺序，尚未分配版本。编号回链到 [Aurora 问题清单与实测记录](../.agents/specs/2026-12-31-0.6.4-aurora/issue.md)。已解决的反馈保留在原验收记录中。

| 分类 | GitHub Issue |
| --- | --- |
| 缺陷 | [#52 `shell -n` 错误补全](https://github.com/hzhq1255/kubenav/issues/52) |
| 优化 | [#54 大目录首屏与内存](https://github.com/hzhq1255/kubenav/issues/54) · [#55 批量导入与事务恢复](https://github.com/hzhq1255/kubenav/issues/55) · [#60 终端视觉与操作效率盲评](https://github.com/hzhq1255/kubenav/issues/60) |
| 帮助优化 | [#61 顶层列出命令用途，参数下沉到子命令帮助](https://github.com/hzhq1255/kubenav/issues/61) |
| 功能 | [#53 本地命名空间补全](https://github.com/hzhq1255/kubenav/issues/53) · [#56 非交互导入](https://github.com/hzhq1255/kubenav/issues/56) · [#57 `run` 错误分类](https://github.com/hzhq1255/kubenav/issues/57) · [#58 高风险环境标记](https://github.com/hzhq1255/kubenav/issues/58) · [#59 常用环境与快速返回](https://github.com/hzhq1255/kubenav/issues/59) |

### 优先复现与修正

| 事项 | 已观察到的现象 | 下一步与验收重点 |
| --- | --- | --- |
| CLI 分层帮助（[#61](https://github.com/hzhq1255/kubenav/issues/61)） | A16 调整了示例位置，全局帮助仍逐项展开参数。 | `kubenav --help` 按场景列出公开命令和一句用途，引导查看 `kubenav <命令> --help`。逐项迁移参数、匹配与安全说明，核对双语、管道及补全兼容性。 |
| zsh 命名空间补全（B02、B03） | `ns` 补不出已知命名空间；`shell -n` 会补出带 `/` 的环境名 | 先修正目标与参数识别，再评估本地候选。覆盖 `ns`、`shell -n`、`run -n`、空候选和离线使用；不阻塞终端，保留 `--` 后的子命令补全。 |
| 大目录首屏与内存（A35、A36） | 5000 条合成库中，TUI 首屏三次中位数 335 ms，最慢一次 931 ms | 分开测读库、首次排版和绘制，增加同机冷启动与热启动样本，记录中位数、P95、分配量和峰值内存。复查 200 ms 中位数目标及缩放后的焦点。 |

### 需要先定安全与兼容边界

| 事项 | 反馈与证据 | 规划前要回答的问题 |
| --- | --- | --- |
| 非交互导入（A34） | `import --no-edit` 仍需确认，无输入时退出 2，流水线难以无人值守 | 如何显式授权写入并核对目标和范围？保留默认取消、预览失败不提交和锁内复核，覆盖计划过期、冲突及部分来源失败。 |
| 自动化错误分类（A34） | `run` 目标匹配失败和子进程启动失败都可能返回 1 | 评估可机器识别的诊断，区分未匹配、重名、启动失败与子进程自身失败。对照旧脚本、标准流、凭据脱敏及子进程退出码透传。 |
| 批量导入性能（A37） | 本机 500 条空库导入测量中，显式文件同步约占 CLI 耗时的 88% | 评估安装阶段能否复用已同步的暂存文件。先验证中断恢复、回滚、文件权限和摘要一致性，再比较首次导入与重复导入耗时。 |

### 先做体验验证

- **常用环境与快速往返**：用多集群轮值任务比较最近使用、收藏和返回上一环境的操作成本。核对同名、删除后引用、全局与独立会话隔离，以及是否需要持久记录访问历史。
- **生产环境辨识**：验证用户显式标记高风险环境的方案，在无颜色、窄屏和相似名称下测试误选率。不能仅凭名称猜测生产环境。
- **终端视觉与操作效率**：安排新一轮独立盲评，覆盖设计、交互、SRE、新手、高频 CLI 和综合体验。重点观察深浅主题对比度、搜索时布局跳动、密集列表、空库、加载与错误恢复，以及 context 和命名空间切换步骤。记录任务成功率、误操作和可复现步骤，再决定具体改动。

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
