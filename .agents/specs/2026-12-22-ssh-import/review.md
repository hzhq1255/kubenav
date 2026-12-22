# 0.4.3 修复评审

2026-12-22，基于 `66006b3` 的工作区，含未跟踪的新源码及测试。结论：通过。P0、P1、P2、P3 架构发现均为 0。本次不含文档候选和 0.5.0 功能。

## 实现与边界

依据 [架构设计](../../../docs/architecture.md#切换与状态)、[编码规则](../../../docs/coding-rules.md)和[测试规范](../../../docs/testing.md)核对：

- F01：`internal/terminal/tui.go:613` 按 ID 重读，详情和返回后的目录使用同一份数据。`managed.InspectCurrent` 从同一份文件取得详情和摘要，不接管目录记录。`internal/commands/activation/switch.go:85` 复用原有校验，分别在全局提交和 `session.go:182` 的副本事务内复核，不改变锁顺序。普通 CLI 切换仍按原规则接管有效修改。
- F04a：`internal/commands/importconfig/import.go:275` 用刷新决策命中的 ID 取同一事务中的管理信息。两端使用结构化计划，提交仍在锁内重读；没有增加差异字段。
- F05a：`internal/terminal/switch.go:109` 和 `tui_actions.go:99` 共用提示，`activation/override.go` 比较文件身份。多路径不推断实际 context，不读取外部凭据正文，不清除变量。
- F08：`internal/terminal/tui_dialog.go:488` 进入表单时仅清进度文案，任务互斥、取消和写入流程不变。
- 已同步 CLI 和模块契约、索引、架构及更新日志。未改参数、退出码、机器协议、zsh 插件、库和备份格式或依赖。README 和使用 Skill 的操作步骤仍适用。

## 本地证据

Go 1.27.4，darwin/arm64。`make check`、`make test`、`make race` 均退出 0；依赖检查 13 包通过，文档 42 页通过。

- `tui-shared` 通过真实 tmux 与另一 CLI 进程验证前后两次刷新、删除后同名替代及正常切换。`TestSwitchViewedRechecksTargetInBothScopes` 验证拒绝后的全局目标与副本原文不变。
- `TestRefreshPreviewIdentifiesManagedTarget` 修前 CLI 错显源名，修后核对同名多 context 的预览、实际写入和未选条目摘要。`TestSwitchNotice*` 和 `TestTUISwitchReportsOverride` 覆盖覆盖路径、会话、输出流和生效目标。
- `TestTUIEditBusyNotice` 修前中英文 60/80/120×16 均残留加载提示，修后六种组合通过，含保存、取消和读取失败。
- `COVERAGE_DIR=results/coverage-043-local COVERAGE_BASE=v0.4.2 COVERAGE_BASELINE=results/coverage/summary.json make coverage` 退出 0。批次 `results/batch-20261222T085906Z-1fykzkfe`，13/13 通过，含历史协议。报告移至 `results/coverage/043-local/`。Go 88.45%，E2E 75.59%，综合 90.37%，较已有同工具链本机报告高 0.10 个百分点；变更块 91.67% 仅统计已跟踪差异，不含新文件。
- zsh 插桩期间出现 3 次 `coverage meta-data emit failed`，部分进程的覆盖率可能漏计。另用 `CGO_ENABLED=0 GOPROXY=off go build -mod=readonly` 构建临时二进制，`zsh -f tests/shell.zsh` 退出 0。未执行发布预检、远端矩阵或真实集群操作。
