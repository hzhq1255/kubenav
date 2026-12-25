# 0.5.1 验收记录

见[方案](plan.md)。基线 `v0.4.5` 与 `v0.5.0` 均从标签构建。实现者为独立 general（HC DeepSeek V4.1 Flash 1214 high），主会话负责验收。

## 首轮及复查

- 分别复制合成的 v0.4.5 库，由各版程序自行打开。初次跨目录比较时 `configPath` 不同；改用同一迁移后目录、相同条目 ID 对照机器输出。
- 首轮发现 `available` 且整体失败的历史过期后误显绿色、112 列英文地址只剩 `https:/…443`、TUI 服务状态被替换。退回后，过期样例显示红色 `last: authentication failed`，地址保留端口，TUI 恢复历史状态。
- 首轮 `make e2e` 批次 `batch-20261224T123303Z-nxvfhzay` 的 `probe-loopback` 仍断言 `unavailable`。根据前一步身份接口 401 和整体失败断言，更新为精确匹配 `authentication failed`，保留默认标记、版本和地址验证。单项批次 `batch-20261224T123412Z-98p564ea` 通过。
- 第二轮发现宽屏过早换行：中文 120 列历史样例每项三行。要求在保留名称、协议与完整端口的条件下优先同排，英文次字段能放下时合用一条续行。

## 最终工作区验收

独立构建候选程序，以临时 HOME、合成配置和独立 tmux 会话验收。样例见[原始对照](../2026-12-24-v050-terminal-comparison/review.md)。

| ID | 证据 | 结果 |
| --- | --- | --- |
| S1 | 中文 60/80/120 列迁移库：`上次：可用`、`上次：认证失败`、`上次：权限不足` 分别带 SGR 32/31/33。过期的 `available` + 整体失败显示红色 `last: authentication failed`。 | 通过 |
| S2 | 英文 60/80/112/120 列彩色与 `NO_COLOR=` 逐屏比字；禁色和 `TERM=dumb` 无样式，三个非 TTY 样例无 ESC。 | 通过 |
| S3 | 无版本样例 60/80/120 列非空行 13/11/7，60 列比 0.5.0 少两行。120 列无版本地址完整；有历史时四条各一行，保留 `https://` 与 `:6443`。英文 112/120 列长状态各用一条紧凑续行。 | 通过 |
| S4 | 60/80/120 列 TUI 均能同时看见 `华东生产集群-01` 和 `-02`。120 列保留加粗焦点、勾选框及「未探测」。同名碰撞、筛选、勾选与缩放由 `catalog_tui_display_test.go` 验证。 | 通过 |
| S5 | 同库三组 `ls -o json/yaml` 共六次与 v0.5.0 逐字节相同。`ls --schema`、`__command_metadata flags ls`、`__complete ls --` 和无默认时 `current --prompt` 的 stdout、stderr、退出码均一致，最后一项两版均退出 1。 | 通过 |

实现者报告 `make check`、`make test` 通过。主会话复核 `git diff --check`、文档检查（46 页）、依赖方向（13 包）及 `go test -race ./internal/terminal -run 'Test(CatalogList|CatalogDisplayNames|TUIDirectory|TUI.*Batch)' -count=1` 通过。详见[架构评审](review.md)。

最终 `COVERAGE_BASE=v0.5.0 make coverage` 通过，批次 `batch-20261224T125854Z-e98v5ums`，15/15 E2E 通过。综合 91.19%，变更 99.38%，Go 89.73%，存储 87.14%。E2E 单独覆盖率 72.48%，低于 75% 目标，高于 70% 下限；未命中语句较多的路径包括选择器和 TUI 预览。变更块综合未覆盖的是 `tui.go:279` 非正宽度保护；正常目录为名称预留正宽度，保留记录，不为此构造无效界面。没有匹配的综合覆盖率基线，无法判断相对回退。

本地交付验收通过；未提交、未推送、未发版。

## 2026-12-25 发布准备

- 当前基线为正式版 `v0.5.0`（`268fa5b`），本地与远端 `main` 一致；预检时本地、远端均无 `v0.5.1`。本次为人读界面兼容修复，按 PATCH 准备。已按发布工作流提取 `CHANGELOG.md` 对应段落，日期暂定 2026-12-25。
- Docs：已复核 README、界面规范、`ls` 和 TUI 契约、索引，补齐查询筛选与探测排障手册中的状态、过期和换行示例。
- Skill：核对 `SKILL.md`、`references/usage.md`、`references/troubleshooting.md`。既有评测覆盖 `current` 历史和 `probe` 身份判定，相关命令和安全边界不变，未改评测断言。L1/L2 通过，校验器单测 7 项。仅调整显示说明，未做 L3 模型行为复测；未另行分发 Skill，未运行 L4。
- 仍需候选提交、关联 PR 独立审阅、讨论清零与合并后主线 CI。在最终 SHA 上重跑发布差异检查，核对安全扫描、平台矩阵、标签可用性与实际发布日期。
