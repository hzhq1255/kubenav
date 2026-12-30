# KubeNav 路线图

> 核对基准：2026-12-31 / 0.6.2 验收。本文是版本计划，已发布行为以[规格契约](reference/README.md)为准。

## 当前位置

- [v0.6.2](https://github.com/hzhq1255/kubenav/releases/tag/v0.6.2) 完成 I/O、错误处理与国际化治理。见[验收清单](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#验收清单)和[复核记录](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/review.md)。两项 SSH 后续改进由 [#46](https://github.com/hzhq1255/kubenav/issues/46) 跟踪。
- [v0.6.1](https://github.com/hzhq1255/kubenav/releases/tag/v0.6.1) 已发布，完成[领域边界复核](../.agents/specs/2026-12-29-domain-boundaries/plan.md)，验收范围见[架构评审](../.agents/specs/2026-12-29-domain-boundaries/review.md)。
- [v0.6.0](https://github.com/hzhq1255/kubenav/releases/tag/v0.6.0) 已发布。V01–V09 的[本地验收证据](../.agents/specs/2026-12-25-terminal-boundaries/task.md#版本交接与需求追踪)与历史回归分开记录。

- [v0.5.2](https://github.com/hzhq1255/kubenav/releases/tag/v0.5.2) 已修复删除预览脱敏、确认前输出失败和命名空间候选一致性问题。
- `0.4.1` 已交付 Skill 使用文档和终端集成说明。
- [v0.5.1](https://github.com/hzhq1255/kubenav/releases/tag/v0.5.1) 已于 2026-12-25 发布，修复升级后的状态辨识和列表布局。
- 质量基线：Go 普通/竞态测试、zsh、tmux E2E、文档索引和依赖方向检查均可作为发布门禁。
- 主要空白：
  - TUI 仍保留部分旧 CLI 文本适配，后续修改存在双路径漂移风险。
  - 选择器有 3 个非阻断 P3：搜索态字面 `?`、配置无效列标签、60/80 列摘要行数。
  - 真实 SSH、真实集群探测和旧库迁移回滚仍需授权环境验证。

## 版本策略

- 仍处于 `0.x`：兼容功能提升 `MINOR`，兼容修复提升 `PATCH`，不兼容变更按兼容契约提升 `MINOR`。
- 按[发布策略](release.md#发布策略)选择流程，补丁按影响范围补充规格和验证。
- 每版以 8–10 项独立交付为宜，最多 10 项，不为凑数增加需求。候选转正时若已满额，先移出等量需求或顺延。已定交付逐项链接对应 Spec；初步想法只进候选池，不计入版本承诺。验证、文档和发布门禁随功能交付，不单独计数。
- 不在没有迁移、回退和旧样例验证的情况下修改库格式、备份 v1 或机器协议。
- 日期是排期目标，不是发布承诺；P0/P1、真实环境验证或跨版本兼容未过时，推迟发布而不是降低门禁。

## 0.3.1 — 运行时修复

加固 `-e` 的路径检查，保留现有 kube-ps1 钩子，每轮 `precmd` 只查询一次，不跨轮缓存。补齐 `current` 的历史探测信息、`help COMMAND` 和发布前验证。清理不再使用的 TUI 文本适配，保持机器输出不变。

## 0.4.0 — 会话隔离、自动化输出与跨平台构建

**已发布。** 本版共 10 项独立交付（F01–F10）。会话细节见[会话工作项](../.agents/specs/2026-12-16-session-scope/issue.md)、[决策记录](../.agents/specs/2026-12-16-session-scope/plan.md)和[验收清单](../.agents/specs/2026-12-16-session-scope/task.md)。

### 实施顺序与验收

阶段 1 是选型证据，阶段 4 和 6 是验收，不另计功能数。每项包含相应测试、文档、Skill 和迁移说明。

| 阶段 | 交付 | 验收 |
| --- | --- | --- |
| 1. [SQLite 验证](../.agents/specs/2026-12-16-sqlite-driver/issue.md) | Go 1.26 双候选本地验证完成，已选定 `modernc.org/sqlite v1.64.0` | 两者均通过旧库双向读写、事务锁、崩溃恢复、备份互读及四平台本地冒烟；原生平台复验见阶段 5 |
| 2a · F01 [会话存储](../.agents/specs/2026-12-16-session-scope/issue.md#会话数据) | [升级与回退](../.agents/specs/2026-12-16-sqlite-driver/issue.md#活动库升级与回退已确认)：先自动备份再事务升级至 schema v2；用 Go 业务接口管理 `kswitch.db` 的 `sessions` 表 | 迁移备份由用户清理，备份失败不升级、迁移失败回滚；v1 归档排除会话、临时副本和历史备份，旧版可恢复 |
| 2a · F02 [独立会话](../.agents/specs/2026-12-16-session-scope/issue.md#预期行为) | `shell` 支持 `--shell` 和 `-n`，会话内 `use`、`ns` 和 TUI 只改临时副本及会话状态 | 重复进入原地切换，失败保留原值，退出回收；删除来源前警告，副本继续可用；路径冲突时拒绝写入并提示 |
| 2a · F03 [单次执行](../.agents/specs/2026-12-16-session-scope/issue.md#run-单目标执行与自动化) | `run NAME -- CMD` 精确选目标，独立副本，支持 `-n` 和嵌套 `run`，拒绝内层 `kubenav shell` | 选目标不读 stdin；透传标准流、交互、信号和退出码；结束回收，不影响外层会话 |
| 2b · F04 [CLI 标准化](../.agents/specs/2026-12-16-session-scope/issue.md#选项与特殊名称) | 恢复原生参数解析，保留裸调用选择器，移除顶层名称简写、`help` 子命令和 `-e` / `--env`；帮助用 `-h` / `--help` | 选项前后置、`--` 和特殊名称可用；旧选项、未知命令不误切环境 |
| 2b · F05 [zsh 插件](../.agents/specs/2026-12-16-session-scope/issue.md#zsh-快捷入口改名) | `kn` 支持 `-e`、`--env`、`--unset`、`KUBENAV_ALIAS` 和补全；移除旧包装协议及 kube-ps1 钩子 | 只按显式请求修改当前终端变量，拒绝脱离隔离副本；保留已有命令、补全和提示符 |
| 2b · F06 [路径查询](../.agents/specs/2026-12-16-session-scope/issue.md#路径查询) | `path` 原样输出非空 `KUBECONFIG`（含多路径），否则返回全局默认入口；指定名称或 ID 返回单个受管绝对路径 | 只读、非交互，保留软链接入口；路径可确定时不因文件缺失或 YAML 损坏失败 |
| 3 · F07 [条目详情](../.agents/specs/2026-12-16-machine-output/issue.md#show-目标选择) | `show -o json/yaml` 与 `ls` 共用条目模型 | 精确匹配、无交互、返回单个对象；跨版本对照 `ls` |
| 3 · F08 [生效环境](../.agents/specs/2026-12-16-machine-output/issue.md#current-分层模型方案-b) | `current -o json/yaml` 区分作用域、来源条目、全局默认和实际生效配置 | 四种作用域与多路径验证，跨版本对照 `--prompt`、`--get-*` |
| 4. 界面验收 | 核对 F02 的 CLI、选择器与 TUI 作用域一致性 | 按设计规范覆盖布局和交互，不破坏 `Tab`/`?`/`Ctrl-U` 契约 |
| 5 · F09 [SQLite 驱动](../.agents/specs/2026-12-16-sqlite-driver/issue.md#已确认) | 最低 Go 版本升至 1.26，迁移至 `modernc.org/sqlite` | 复跑兼容性测试和跨驱动中断恢复，补齐导入刷新、备份恢复手册 |
| 5 · F10 [发布构建](../.agents/specs/2026-12-16-sqlite-driver/issue.md#发布构建) | Linux Runner 以 `CGO_ENABLED=0` 构建 Linux、macOS 的 amd64 和 arm64 包，竞态测试单独启用 CGO | 构建与原生测试分开，四种产物在目标平台验证导入、列出和切换 |
| 6. 发布验收 | 全量回归、跨版本对照、架构评审和知识库复核 | P0/P1 清零，`check_docs.py` 和 CI 通过，按[发布流程](release.md)验收 |

### 非目标

- `run` 仅执行单目标命令，不做批量调度或 JSON 报告。自动化可用 `ls -o json` 筛选目标，再按 ID 分别调用 `run`。
- 不做受管 YAML 修复、路径解析修复或备份格式升级。
- 不迁移 TUI 框架，不改备份 v1；除明确移除的 `-e` 包装协议外，保留既有 zsh 机器协议。

## 0.4.1 — 补丁迭代

**2026-12-21 已发布。** [发布工作流](https://github.com/hzhq1255/kubenav/actions/runs/50764160159)已完成。

- [x] F01 [KubeNav Skill 使用文档拆分](../.agents/specs/2026-12-18-skill-references/issue.md)：正文保留核心规则和导航，按需加载使用场景、机器输出、安全与恢复、排障说明。
- [x] D01 [SQLite 校验耗时基准](../.agents/specs/2026-12-18-skill-references/performance.md)：保留严格校验，本轮不改运行时。
- [x] D02 [Bash 和 zsh 的 Oh My Posh 适配](../skills/kubenav/references/oh-my-posh.md)。
- [x] D03 [原生 zsh 和 Oh My Zsh 安装与更新](../skills/kubenav/references/installation.md)：独立文件安装。

D04 正式模型行为评测暂缓，未列入本轮交付。

## 0.4.2 — 质量工程专项

**2026-12-21 需求冻结。** 基于 `v0.4.1`，8 项必做、2 项候选。下表为实施顺序，逐项验收见[冻结需求](../.agents/specs/2026-12-21-quality-engineering/issue.md)。

| 阶段 | 必做 |
| --- | --- |
| 基础检查 | QE01 统一质量检查入口、QE02 架构自动化门禁、QE03 依赖与安全检查 |
| 度量 | QE04 性能基准与回归比较、QE05 覆盖率分级与回退检查 |
| 可靠性 | QE06 故障注入与恢复测试、QE07 跨版本兼容性矩阵 |
| Skill 治理 | QE10 质量工程 Skill、存量 Skill 修正与校验 |

QE08 需求与测试追踪、QE09 自动化质量报告保留为候选。本版于 2026-12-22 发布，[四平台 CI](https://github.com/hzhq1255/kubenav/actions/runs/50999296706) 通过。

## 0.4.3 — 切换安全与提示修复（PATCH）

**2026-12-22 已发布。** 基于 `v0.4.2`，交付 4 项必做，2 项文档候选未纳入。逐项验收见[冻结需求](../.agents/specs/2026-12-22-ssh-import/issue.md)。

| 优先级 | 范围 |
| --- | --- |
| P0 必做 | F01 防止 TUI 根据过期详情切换 |
| P1 必做 | F04a 刷新预览使用实际受管名称；F05a 全局切换提示说明 `KUBECONFIG` 覆盖；F08 修复编辑时残留的加载提示 |
| P2 候选 | F06 说明模糊匹配与精确匹配规则；F07 补充首次接管已有配置的指南 |

## 0.4.4 — CI 运行环境（PATCH）

CI 统一使用 Ubuntu amd64。继续交叉编译四个平台的归档并检查目标架构，原生执行 Linux amd64 包。发布工作流和用户命令不变。

## 0.4.5 — 质量工程收尾与交互修复（PATCH）

**2026-12-23 已发布。** 基于 `v0.4.4`，[主线 CI](https://github.com/hzhq1255/kubenav/actions/runs/51276677681) 通过，交付 [8 项冻结需求](../.agents/specs/2026-12-23-quality-closeout/issue.md)。未增加产品命令，未改匹配规则、机器协议或存储格式。

| 范围 | 必做 |
| --- | --- |
| 质量工程 | QE08 需求与验收追踪、QE09 Markdown/JSON 质量报告 |
| 交互修复 | R01 切换目标消失提示、R02 自定义快捷键提示、R03 编辑表单页脚、R04 目录软链误报 |
| 帮助与指南 | F06 匹配规则、F07 首次接管普通配置及回退 |

选择器搜索态 `?`、无效列标签、窄屏摘要行数仍为 P3 候选，未纳入本次交付。

## 0.5.0 — 恢复、导入与环境管理（MINOR）

**2026-12-24 已发布。** 以 `v0.4.5` 为兼容性对照基线，交付 10 项功能。新增需求进入 0.6+ 候选池。

实施顺序和接口边界见 [0.5.0 技术方案](../.agents/specs/2026-12-22-ssh-import/plan.md)，逐项验收见[追踪表](../.agents/specs/2026-12-22-ssh-import/plan.md#验收追踪)。

### 必须完成

| 项 | 交付 | 验收 |
| --- | --- | --- |
| [F02 SSH 密码认证](../.agents/specs/2026-12-22-ssh-import/issue.md) | 交互导入和刷新使用 OpenSSH 临时连接 | 同一次操作不重复认证；非交互不等待输入；不安装公钥 |
| [F03 管理列表](../.agents/specs/2026-12-22-ssh-import/issue.md) | `ls` 突出名称、分组、标签、默认标记和可用性；具体原因用 `probe` 查看 | 离线展示可用、不可用或未知；探测记录满 24 小时显示未知，不改变筛选和 JSON/YAML |
| [F04b 刷新差异预览](../.agents/specs/2026-12-22-ssh-import/issue.md) | 展示地址、命名空间变化与共享影响 | 覆盖仅修改本地命名空间的刷新；取消不写入 |
| [F05b 独立会话反馈](../.agents/specs/2026-12-22-ssh-import/issue.md) | 进入和退出交互式 `shell` 时说明作用域 | 不污染 `run` 或子进程标准流，退出状态不变 |
| [探测机器输出](../.agents/specs/2026-12-16-machine-output/issue.md) | `probe -o json/yaml` 逐目标返回 `service`、`authentication` 和整体结论 `success` | 覆盖当前配置、指定目标、`--all`；部分失败保留结果，退出码及历史写入范围不变 |
| [离线 `--schema`](../.agents/specs/2026-12-16-machine-output/issue.md) | `ls`、`show`、`current`、`probe` 从机器输出结构及其标签反射生成 JSON Schema Draft 2020-12 | 不读库、不联网、不交互；用实际 JSON 和解码后的 YAML 校验契约 |
| [受管 YAML 修复/恢复](../.agents/specs/2026-12-15-runtime-hardening/plan.md) | 对结构失效、context 不匹配或引用失效的受管条目提供明确的修复入口；先预览、备份，再由用户确认 | 旧库和损坏样例；取消/失败不改原文件；不静默覆盖 |
| [路径解析修正](../.agents/specs/2026-12-15-runtime-hardening/plan.md) | 修正本地导入、SSH 导入、备份/恢复中的 `软链接/../` 解析，保持来源标识和刷新匹配 | 软链接、相对引用、跨目录样例；旧条目仍可刷新 |
| [导入体验](../.agents/specs/2026-11-26-kswitch/task.md#收口与移交) | 导入向导路径补全；TUI 批量分组/标签（首版延后项，分别计数） | CLI/TUI 行为一致；取消不落库 |
| 外部验证门禁 | 在授权环境验证真实 SSH、真实集群探测、旧库迁移和回滚 | 记录环境、版本和结果；不以模拟测试代替 |
| 文档 | 补「探测与排障」「zsh 集成」手册；修复/路径行为写入契约 | `check_docs.py` 通过 |

### 跨项决策，不重复计数

- [F09 服务状态与身份认证](../.agents/specs/2026-12-22-ssh-import/issue.md)：`probe` 区分服务与认证，受管历史增存最近一次整体结论，不保存认证过程。F03 在 24 小时内按整体结论展示，明确认证失败显示「不可用」。`ls --status` 仍筛选历史服务状态。

### 非目标

- 不引入加密备份 v2、云同步、跨 context 自动拼装或自动淘汰。
- 不扩展 Windows 支持；不重写 TUI 框架。
- 不在本版本承诺旧二进制读取新库或新备份。

## 0.5.1 — 恢复列表高亮与目标辨识（PATCH）

2026-12-25 已发布。[本地验收](../.agents/specs/2026-12-24-v051-terminal/task.md)、[PR #38](https://github.com/hzhq1255/kubenav/pull/38)、[主线 CI](https://github.com/hzhq1255/kubenav/actions/runs/51705705237) 和[发布工作流](https://github.com/hzhq1255/kubenav/actions/runs/51706831207)均已完成。

依据 [0.4.5 与 0.5.0 终端对照](../.agents/specs/2026-12-24-v050-terminal-comparison/review.md)，按[技术方案与验收表](../.agents/specs/2026-12-24-v051-terminal/plan.md)推进：

1. 恢复 `ls` 的历史状态色与原因，清楚区分上次观测和当前可用性。
2. 收紧空字段占用，优先保留地址和名称；TUI 勾选时仍能辨认相近目标。
3. 用两个已发布标签复测升级、颜色和布局，对照 0.5.0 机器输出。独立验收后再进入发布预检。

## 0.6.x — 后续架构复核

`0.6.1` 已交付：

- CLI 和 TUI 共用删除引用提示、导入预计写入判断和探测状态展示。本地路径补全由 `ui/completion` 管理。
- SSH 连接和清理留在导入域，移除闲置测试夹具。
- 跨模块集成测试迁至 `tests/integration`，保留原验收标识。全仓测试使用 `./...`。

按独立变化原因决定是否拆包，保留活动库的事务和恢复边界。

### 0.6.2 — I/O、错误处理与国际化规范（PATCH）

Printer 仅格式化已准备好的 CLI 数据，不参与选择、确认、业务执行、退出判断或全屏绘制。保留专用协议已有的字段净化及 SSH 认证交接与读取隔离。[冻结记录](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#冻结记录)列出专项复核与 A 批证据。K01–K14 是候选验收编号。

以 `v0.6.1` 为兼容基线。`cli/output` 统一消息输出和[多格式数据输出](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#多格式数据输出)，`common/errs` 保存安全诊断和原始错误链。`common/i18n` 负责语言选择与译表查找，CLI 与 TUI 通过 `interaction` 共用安全诊断呈现规则。详见[全局预览图](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#全局预览图)、[分批改造计划](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#分批改造计划)与[验收清单](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#验收清单)。

| 顺序 | 交付内容 | 关键约束 |
| --- | --- | --- |
| 1 | [K01–K03 标准流与写入失败](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#标准流与写入失败) | 统一分派现有人读、JSON、YAML 输出，保留 Printer 扩展点及各命令格式限制；确认前和提交后分别处理 |
| 2 | [K04–K06 错误与诊断](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#错误与诊断) | 选择安全模板与参数，展示时统一翻译；保留错误身份、诊断顺序和退出语义 |
| 3 | [K07–K08 国际化](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#国际化) | `i18n.Language` 按键、模板和语境查找译文，中文集中在 `common/i18n/zh.go` |
| 4 | [K11–K14 界面与语言兼容](../.agents/specs/2026-12-30-0.6.2-io-diagnostics/plan.md#tui-与交互式界面) | 覆盖 TUI、向导、选择器和路径补全；验证双语操作一致性、译表完整性和语言扩展能力 |

K09 安全诊断与 K10 自动检查随各项交付。新增命令、语言、机器字段、探测展示增强及选择器改版另行评估。涉及公开契约变化时，先按[版本判定](release.md#版本判定)重新定范围。

## 0.6+ 候选，不排期

- 从 0.5.0 候选池顺延：选择器 P3（搜索态字面 `?`、配置无效列标签、60/80 列摘要行数）及备份校验/恢复演练诊断。独立修复可按后续 PATCH 评估。
- F09 后续候选：若需要离线筛选上次身份结果，另按 MINOR 评估记录与筛选，先验证旧库、备份和机器输出兼容性。
- 多 Context 扩展（初步想法）：评估从合并后的 `KUBECONFIG` 导入、将多个受管条目聚合导出。尚未确定命令、冲突处理或发布版本。保留现有[多 Context 拆分导入](reference/cli/import.md)和[多路径读取](reference/cli/current.md)，受管条目与会话副本继续采用单 Context。
- Backup v2：评估用 `entries.json` 替换归档内 SQLite 快照，单独验证迁移、回退和旧样例。备份加密另议。
- `ls` 排序或额外机器视图，保持已有字段和人读默认兼容。
- `go-template`、`custom-columns`、`jsonpath` 等新格式列为 `0.7.0` 候选，按 MINOR 单独评估。复用现有公开字段，先确定模板输入、安全限制和失败语义。`0.6.2` 不开放新参数。
- TUI 框架评估：仅当 TUI 功能继续扩张、异步/表单复杂度明显上升时做限时 spike；不以“更成熟”为唯一理由重写。
- 批量操作的范围预览和引用阻断提示优化；更多批量操作、主题定制和跨平台终端能力。

## 共同质量门禁

见[版本与发布](release.md#发布策略)和[测试规范](testing.md#补丁追加检查)。

## 相关文档

- [版本与发布](release.md)
- [规格契约索引](reference/README.md)
- [场景手册](guides/README.md)
- [终端界面设计](design.md)
