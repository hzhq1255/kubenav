# 0.5.2 安全补丁架构评审

2026-12-28，`fix/0.5.2-security` 工作区，起点 `8452ee9`，兼容基准 `v0.5.1`。本地架构自查通过，P0/P1 均为 0。独立 PR 审阅和发布放行另行核验。

## 变更范围

相对 `v0.5.1`，生产代码涉及 `commands/activation` 和 `terminal` 两个包、10 个文件，新增 61 行、删除 15 行。未达到 5 包、15 文件或增删 1,000 行的专项阈值。无新依赖，未改 zsh、库布局、备份格式、协议或写入顺序。

`activation` 有 5 个生产文件、1,162 行；`terminal` 有 39 个、9,179 行。后者已超过职责复审阈值。本次只在终端层统一处理预览输出错误，业务判断仍归用例。改动涉及的超限文件 `locale_zh.go`（619 行）只补一条译文，保留现有词表归属。终端拆分留给 0.6.0。

## 安全与兼容性

按 `docs/architecture.md` 的「包职责与依赖」「用例与界面」「兼容契约」和 `docs/coding-rules.md` 的「安全与数据边界」「文件、进程和写入」复核。`check_boundaries.py` 检查 13 个包通过。

| 位置 | 修复前复现 | 修复后定向验证 |
| --- | --- | --- |
| `internal/commands/activation/remove.go:51` | CLI/TUI 的普通和阻断预览均暴露 API 路径 | `TestRemovalPreviewOmitsServerPath` 验证共享预览只保留来源，取消或拒绝后原件和条目仍在 |
| `internal/terminal/ui.go:76`、`remove.go:22`、`catalog.go:293`、`backup.go:41` | 三个命令在部分输出失败后仍消费确认并写入 | `TestWriteRequiresCompletePreview` 验证退出 1、确认未读、原条目和文件摘要不变、恢复目标未创建。导入和修复保留各自的错误文案 |
| `internal/commands/activation/switch.go:328` | 本地和在线候选接受两次读取间被替换的原件 | `TestNamespaceRejectsMixedSnapshot` 验证拒绝并保留外部修改。复核在库事务内完成，网络请求仍在锁外。直接指定名称和会话副本走原路径 |

使用 Go 1.26.12 从 `v0.5.1` 源码构建旧二进制，在临时 HOME 创建合成库。中英文各对照 20 组命令，包括帮助、补全、命令元数据、提示符、五个 `--get-*`、`path`、`ls` 和 `current` 的 JSON，退出码、stdout、stderr 一致。另对照全局默认删除保护，仍拒绝删除并隐藏 API 路径。旧版备份恢复到新目录后，ID、名称和 YAML 字节一致。

## 本地验证

`COVERAGE_BASE=v0.5.1 make check test race coverage` 通过，E2E 15/15，批次 `results/batch-20261228T022150Z-71zhaahl`。Go 89.75%，综合 91.20%，存储 87.14%，变更块 98.31%。缺少同条件基线，综合回退幅度未知。

该批次在提交前运行，E2E 语句覆盖率 72.47%，低于 75% 目标。变更中 E2E 未触发的预览写入失败和快照不一致已通过 Go 故障注入覆盖。Skill L3 未运行，安全扫描和完整 CI 按最终提交另行核验。

[独立代理审阅](https://github.com/hzhq1255/kubenav/pull/39#pullrequestreview-6525296422)指出两个测试缺口。补充 `TestNamespaceRejectsChangedDigestOnReread`，在二次读取前修改原件，验证摘要错误、空候选及外部修改保留；`TestWriteRequiresCompletePreview` 增加无显式错误的短写，复用退出码、确认输入和数据状态断言。两项定向回归通过。
