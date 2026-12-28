# 规格契约索引

> 核对基准：2026-12-28 / 0.6.0 B1 存储包迁移

本目录记录 KubeNav 当前的对外行为边界。规则来源是[架构设计](../architecture.md)，实现细则见[编码规则](../coding-rules.md)。

## 子命令

| 命令 | 用例包 | 契约页 |
| --- | --- | --- |
| `backup` | `commands/transfer` | ✅ [backup](cli/backup.md) |
| `current` | `commands/activation` | ✅ [current：实际配置与探测历史](cli/current.md) |
| `edit` | `commands/directory` | ✅ [edit](cli/edit.md) |
| `repair` | `commands/importconfig` | ✅ [修复损坏条目](cli/repair.md) |
| `import` | `commands/importconfig` | ✅ [本地路径补全、导入与刷新差异](cli/import.md) |
| `ls` | `commands/directory` | ✅ [列表字段、离线可用性、筛选与机器输出](cli/ls.md) |
| `ns` | `commands/activation` | ✅ [ns：候选与提交复核](cli/ns.md) |
| `probe` | `commands/probe` | ✅ [实时探测与机器输出](cli/probe.md) |
| `restore` | `commands/transfer` | ✅ [restore](cli/restore.md) |
| `rm` | `commands/activation` | ✅ [rm：删除预览脱敏与确认](cli/rm.md) |
| `show` | `commands/directory` | ✅ [show](cli/show.md) |
| `tui` | `internal/terminal` | ✅ [全屏管理、批量编辑与目标失效提示](cli/tui.md) |
| `use`、裸 `kubenav`、zsh `kn` | `commands/activation` | ✅ [切换作用域、过期选择与终端覆盖提示](cli/use.md) |
| `shell` | `commands/activation` | ✅ [独立会话提示、编号选择与输入继承](cli/shell.md) |
| `run` | `commands/activation` | ✅ [run：目标与命令分隔](cli/run.md) |
| `path` | `catalog`、`storage` | ✅ [path](cli/path.md) |
| `--help`、`--schema`、`__complete`、`__command_metadata` | `internal/terminal` | ✅ [帮助、离线 Schema 和补全](cli/help.md) |

## 模块

| 包 | 职责摘要 | 契约页 |
| --- | --- | --- |
| `cmd/kubenav` | 进程入口，只做参数传递和退出码 | ✅ [cmd](modules/cmd.md) |
| `internal/terminal` | CLI/TUI 组装、参数、本地化、机器输出 | ✅ [terminal](modules/terminal.md) |
| `internal/commands/activation` | 生效环境、全局/会话切换、删除、命名空间 | ✅ [activation](modules/activation.md) |
| `internal/commands/directory` | 目录读模型、搜索、管理信息更新 | ✅ [directory](modules/directory.md) |
| `internal/commands/importconfig` | 来源读取、转换、预览与提交 | ✅ [importconfig](modules/importconfig.md) |
| `internal/commands/probe` | 探测判定、取消与历史保存 | ✅ [probe](modules/probe.md) |
| `internal/commands/transfer` | 整库备份、校验与恢复 | ✅ [transfer](modules/transfer.md) |
| `internal/catalog` | 条目、来源、搜索与冲突规则（纯目录） | ✅ [catalog](modules/catalog.md) |
| `internal/storage` | SQLite 迁移、私有 YAML、会话归属与回收、锁、摘要、事务恢复 | ✅ [storage](modules/storage.md) |
| `internal/managed` | 按 ID 读取并校验受管条目 | ✅ [managed](modules/managed.md) |
| `internal/kube` | kubeconfig 解析、合并、引用校验、API 探测 | ✅ [kube](modules/kube.md) |
| `internal/backup` | v1、v2 归档格式与校验 | ✅ [backup](modules/backup.md) |
| `internal/localfs` | 文件系统基础操作 | ✅ [localfs](modules/localfs.md) |

## 补写一页

1. 先读实现和现有测试，确认行为，不要按帮助文字推断。
2. 复制同类页面的结构：语法、选项、行为、输出与退出码、副作用、错误与边界、兼容性、相关文档。
3. 只写稳定、可观察的部分。人读表格和措辞不作为脚本契约；机器协议要单独列出字段和顺序。
4. 在本页状态列改为 ✅，并在[文档入口](../README.md)的维护流程下运行链接与索引检查。
