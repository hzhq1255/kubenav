# KubeNav 0.4.0 架构评审

> **整改后独立复审通过，P0 × 0、P1 × 0。** 下文按时间保留历次评审，以最后一节为准。

2026-12-17 · 基准 `v0.3.1` 至 `dev` 工作区（含未跟踪实现和测试） · **有条件通过**：P0 0，P1 0，P2 1。此结论仅针对本地变更，不替代远端发布门禁。

## 范围与通过项

- F01–F03：`library` 独占数据库、快照、私有副本与事务恢复；`activation` 绑定作用域并校验来源。CLI 和 TUI 在切换时走同一入口。等待进程和标准流适配位于 `terminal/process.go:110`，不跨进程持库锁。`library/lease.go:108,143` 以摘要、意向和改名状态恢复。依据：[切换与状态](../../../docs/architecture.md#切换与状态)。
- F04–F08：`catalog.ExactID` 统一精确匹配，机器 `show` 与 `ls` 复用条目对象，`current` 按实际来源报告作用域。已移除的语法由拒绝测试保护；保留协议由 0.3.1 独立二进制对照。详见[任务记录](task.md)。
- F09–F10：`library/migration.go:36` 在库锁内恢复、验库、备份、验证后事务升级；验证复用 `backup` 的解包逻辑，不反向导入。归档仅含 v1 逻辑条目与受管 YAML。测试含失败回滚、跨驱动中断恢复及双向归档。依据：[兼容契约](../../../docs/architecture.md#兼容契约)。
- 依赖方向检查 13 包通过；Go 1.26.10 全量测试、Vet、Race、隔离 zsh、tmux 10/10、41 页文档检查通过。Skill 2.0.0 数据集静态校验与校验器 7 项单测通过，不代表模型行为评测。

## P2：失效 PID 重用时延迟清理

`internal/library/lease.go:187` 要求等待者与直接子进程均明确不存在才清理。PID 若已复用，过期副本可能延长保留时间。按[文件、进程和写入](../../../docs/coding-rules.md#文件进程和写入)优先避免误删；后续可用进程启动身份进一步判定，不能按目录年龄强删。

## 发布前

本地 amd64 冒烟为转译；四种原生平台 CI、合并后 `main` CI、上一个标签至 `HEAD` 的知识库差异及最终归档校验待执行。未访问真实集群或内部 SSH。

### PR #13 增量复核

`b839e7f` 的四个原生 `verify` 均通过；首次 Linux tmux 作业中 `native-picker` 等待超时，`zsh-sessions-protocol` 报 OSError。`tests/e2e_scenarios.py:186` 起改用临时 HOME 中的子 Shell 提示符同步输入，并用前台程序响应验证 `fg`，不以终端回显充当证据。仅测试夹具变更，不修改程序或真实 zsh 配置；本地定向复测 2/2，增量评审未发现 P0/P1。已按 `v0.3.1..b839e7f` 复核终端、模块、手册及知识库索引。

`d9887a2` 的 Linux tmux 仍失败。在 Ubuntu 24.04 容器以普通用户和可写补全目录复现全局 `compinit` 等待确认。`prepare_child_prompt` 在临时 ZDOTDIR 禁用后续全局启动脚本，保留子 Shell 自身的 `.zshrc` 和真实交互。另修正 API 搜索尚未刷新就读取旧列表的竞态。按编码规则的隔离验证要求复核，未改业务边界或协议，P0/P1 为 0。相同容器及 macOS 均通过两项定向测试。

## 2026-12-17 独立复核：`v0.3.1..d310eae`

### 验收证据与遗漏

- [PR CI](https://github.com/hzhq1255/kubenav/actions/runs/49994810483) 5/5 通过；本轮复查依赖方向 13 包、文档索引 41 页通过。`.github/workflows/ci.yml:41–49` 在四个原生系统构建并测试，Race 仅 Ubuntu amd64。`.github/workflows/release.yml:24–43` 另行交叉编译和打包。PR 验证的是相同源码，不是最终发布归档。
- **P2 · 历史协议缺少持续回归**。`.github/workflows/ci.yml:68–69` 未传 `--baseline`，远端实为 9 通过、1 跳过。本轮用 v0.3.1 基线在本地重跑 `historical-cli-protocol` 通过（`results/batch-20261217T070446Z-hnnjqp9r`）。按[兼容契约](../../../docs/architecture.md#兼容契约)，建议在发布前任务中提供固定旧版并拒绝跳过。
- **P2 · 复合验收缺少逐项证据**。`task.md:17–30,35–45` 和 `../2026-12-16-machine-output/issue.md:68–75` 多项未勾选。`tests/e2e_scenarios.py:260–287` 两个会话分别使用 alpha 和 beta，不能证明 S4 的同源并发隔离。按[验证规则](../../../docs/coding-rules.md#验证)补同源双会话、会话内 TUI、同一外层并发 run 和窗口缩放记录。未勾选不等于功能缺失。
- **P3 · 旧协议描述残留**。`AGENTS.md:10,25` 和 `docs/reference/modules/cmd.md:20` 仍提及旧包装或提示符职责，与[当前兼容契约](../../../docs/architecture.md#兼容契约)冲突，后续应统一为补全和快捷入口。

### 阻断项（@general 隔离复现，主审复核实现）

使用临时 HOME、合成条目和从 v0.3.1 标签构建的旧版。以下命令只用于隔离库。依据：[切换与状态](../../../docs/architecture.md#切换与状态)、[活动库迁移与备份适配](../../../docs/architecture.md#活动库迁移与备份适配)、[兼容契约](../../../docs/architecture.md#兼容契约)、[run](../../../docs/modules/commands/activation/run.md) 和 [restore](../../../docs/modules/commands/transfer/restore.md)。

1. **P0 · F02/F03 隔离失效**。`internal/terminal/wiring.go:14–23`、`internal/commands/activation/session.go:47–50`、`switch.go:79–84`。全局为 prod 时，`kubenav run prod -- env -u KUBENAV_SESSION kubenav use dev` 返回 0，父环境默认变成 dev。空标记被拦截，缺失标记却进入全局。统一在写入前核对实际路径是否为已登记副本，缺标记时拒绝写入，既不认领也不影响普通外部配置。回归 CLI、kn、TUI。
2. **P0 · F01/F03 凭据副本残留**。`internal/library/lease.go:108–140,166–215`、`internal/terminal/process.go:118–125`。子程序对副本追加 YAML 注释并退出 0，`current` 降为 environment，外层退出 1，文件和记录仍在，下次创建也不回收。将身份、内容校验与清理授权分开；核实私有目录及文件身份后仅清理确定归属的文件，拒绝跟随替换路径。补合法写入、恶意替换和退出码测试。
3. **P1 · F01/F02 清理中断阻塞删除**。`internal/library/lease.go:40–70,166–185,207–214`、`internal/commands/activation/remove.go:44–58`。在副本目录另建 `other`，退出时配置已删、目录删除失败、记录未删。下一次 `run` 后 `rm` 仍因副本缺失无法预览。清理应可重复执行，区分失效记录、活跃引用和归属未知的文件，不递归删除未知内容。
4. **P1 · F01/F09 合法外部修改阻塞升级**。`internal/library/migration.go:36–63`、`internal/backup/archive.go:84–90,125–175`、`internal/commands/transfer/transfer.go:46–61`。v0.3.1 导入后给受管 YAML 追加注释，新版 `ls`、`backup` 均报摘要不符；库仍为 v1，旧版执行备份接管后可升级。迁移应复用合法内容接管规则，生成一致快照；不能跳过摘要、结构及 context 校验。
5. **P1 · F01/F09 空旧库无法原地恢复**。`internal/library/restore.go:140–155,177–208`、`migration.go:47–63`。旧版备份后删除全部条目，新版恢复预检先升级并创建 `backups/`，随即把该目录判为额外文件，未确认便改变目标，重试失败。将预检与提交分离，严格验证并保留历史备份目录；覆盖空 v1、已迁移空 v2、取消及未知文件拒绝。

### 其他可维护性问题

- **P2 · F02** `internal/terminal/tui.go:229–248,608–621`：主界面仅标全局默认，按 `u` 前看不出写入范围。按[设计规范](../../../docs/design.md)显示实际作用域并覆盖窄屏、双语和冲突状态。
- **P2 · F08** `internal/commands/activation/switch.go:188–230`、`internal/terminal/switch.go:125–151,188`：实际配置与全局默认分次读取，并发切换可能混用两个时点。静态发现，未压力复现。建议由 activation 在同一锁内返回完整快照。
- **P2 · F05** `kubenav.plugin.zsh:33–38`：隔离 zsh 预设 `compdef _files kubenav` 后加载插件，主命令补全被覆盖。明确主命令与快捷名冲突策略并补测。
- **P2 · F04/F05/F09** `docs/architecture.md:3,124` 与同页 112、132 行冲突，`internal/terminal/cli.go:23` 还描述顶层简写。按现行架构统一。

F04、F06、F07 主流程基本完成；F05、F08 有上述缺口；F10 原生 CI 已确认，发布归档待验。F01–F03、F09 须修复并用上述反例复验后再评审。未修改实现或执行发布操作。

## `d310eae` 后本地整改复查

按[编码规则](../../../docs/coding-rules.md#文件进程和写入)核对：作用域校验移至共享用例，缺失标记反查登记路径；副本区分设备与 inode 归属、内容摘要、进程启动身份和清理资格。登记空文件后才写凭据，改名后由文件身份恢复；普通编辑可回收，未知文件保留。迁移用内存投影生成经校验的 v1 归档，摘要和 DDL 一并提交；空库恢复在确认前只读，确认后锁内重新预检。`current` 共享快照，TUI 显示写入范围，插件保留已有补全。测试及历史基线见[任务记录](task.md)。

本地 Go 1.26.10 全量、Vet、Race、zsh、tmux、四平台候选打包、13 包边界和 41 页文档校验通过。首次与交叉编译并行的 Race 在 TUI 恢复预览等待超时，单项连续两次及全量 Race 重跑通过。远端尚未覆盖本地整改。

### 第二轮复审与修复

@general 独立复现确认原五个案例均已修复，新增两个阻断条件：

- **P0**：`internal/commands/activation/session.go:53` 原路径字符串比较漏掉硬链接和 macOS 大小写别名。`internal/library/lease.go:47` 起由 `ReferencesCopy` 在库锁内对所有配置路径比较实际文件身份，保留字面路径与软链识别；该判断不能用来认领副本。`tests/shell.zsh` 覆盖多路径、硬链接、软链、支持时的大小写别名和普通外部路径对照。
- **P1**：`internal/commands/activation/switch.go:214` 起将 `Effective` 与 `Current` 分开。getter、提示符和当前探测只读实际配置，不为全局关联打开无关旧库；完整查询仍在锁内形成快照。使用 0.3.1 在健康与损坏 v1 库上对照六种外部查询，核对原始字节、数据库未变及无自动备份。
- **P2**：未发布的 `d310eae` 开发库与修订后的 v2 严格 DDL 不同。保留严格校验，已在[恢复手册](../../../docs/guides/backup-restore.md)记录原开发版导出 v1 再恢复到新库的路径。

修复后全量 Go、Vet、Race、隔离 zsh、`results/batch-20261217T073908Z-1mt601rz` 10/10、四平台重新打包与本地冒烟均通过。amd64 由转译执行；原生 CI 需提交后验证。

### 最终独立复验：通过

@general 在隔离环境复验了第二轮反例。真实 zsh 下，缺失标记时原路径、大小写别名、硬链接、软链及包含硬链接的路径列表均拒绝切换，普通外部配置仍可切换。健康和损坏的 v1 库各验证六种外部查询，12/12 与 0.3.1 输出逐字节一致，stderr 为空，数据库字节未变且未创建备份。

另用 `d310eae` 导出两个条目的 v1 归档，新构建恢复后 ID、摘要、名称和 YAML 全部一致，可执行 `run`。13 包依赖检查通过。解除本次架构评审阻断，远端 CI 和正式发布按各自门禁验收。
