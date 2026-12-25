# 模块与命令契约索引

> 核对基准：2026-12-25 / 源码包与知识库模块映射

从[模块表](#模块)进入源码包，或按命令查看行为契约。新增、迁移和验证步骤见[开发手册](../development.md)。共用界面见 [terminal 视觉基线](terminal/visual/README.md)。

## 子命令

| 命令 | 用例包 | 契约页 |
| --- | --- | --- |
| `backup` | `commands/transfer` | ✅ [backup](commands/transfer/backup.md) |
| `current` | `commands/activation` | ✅ [current：实际配置与探测历史](commands/activation/current.md) |
| `edit` | `commands/directory` | ✅ [edit](commands/directory/edit.md) |
| `repair` | `commands/importconfig` | ✅ [修复损坏条目](commands/importconfig/repair.md) |
| `import` | `commands/importconfig` | ✅ [本地路径补全、导入与刷新差异](commands/importconfig/import.md) |
| `ls` | `commands/directory` | ✅ [列表字段、离线可用性、筛选与机器输出](commands/directory/ls.md) |
| `ns` | `commands/activation` | ✅ [ns：候选与提交复核](commands/activation/ns.md) |
| `probe` | `commands/probe` | ✅ [实时探测与机器输出](commands/probe/probe.md) |
| `restore` | `commands/transfer` | ✅ [restore](commands/transfer/restore.md) |
| `rm` | `commands/activation` | ✅ [rm](commands/activation/rm.md) |
| `show` | `commands/directory` | ✅ [show](commands/directory/show.md) |
| `tui` | `internal/terminal` | ✅ [全屏管理、批量编辑与目标失效提示](terminal/tui.md) |
| `use`、裸 `kubenav`、zsh `kn` | `commands/activation` | ✅ [切换作用域、过期选择与终端覆盖提示](commands/activation/use.md) · [选择器画面](terminal/visual/selector.md) |
| `shell` | `commands/activation` | ✅ [独立会话提示、编号选择与输入继承](commands/activation/shell.md) |
| `run` | `commands/activation` | ✅ [run：目标与命令分隔](commands/activation/run.md) |
| `path` | `catalog`、`library` | ✅ [path](library/path.md) |
| `--help`、`--schema`、`__complete`、`__command_metadata` | `internal/terminal` | ✅ [帮助、离线 Schema 和补全](terminal/help.md) |

## 模块

| 包 | 职责摘要 | 契约页 |
| --- | --- | --- |
| `cmd/kubenav` | 进程入口，只做参数传递和退出码 | ✅ [cmd](cmd/kubenav/README.md) |
| `internal/terminal` | CLI/TUI 组装、参数和交互 | ✅ [terminal](terminal/README.md) |
| `internal/terminal/render` | 字格与字素排版 | ✅ [render](terminal/render/README.md) |
| `internal/terminal/locale` | 语言选择和文案 | ✅ [locale](terminal/locale/README.md) |
| `internal/terminal/protocol` | 机器输出和 Schema | ✅ [protocol](terminal/protocol/README.md) |
| `internal/commands/activation` | 生效环境、全局/会话切换、删除、命名空间 | ✅ [activation](commands/activation/README.md) |
| `internal/commands/directory` | 目录读模型、搜索、管理信息更新 | ✅ [directory](commands/directory/README.md) |
| `internal/commands/importconfig` | 来源读取、转换、预览与提交 | ✅ [importconfig](commands/importconfig/README.md) |
| `internal/commands/probe` | 探测判定、取消与历史保存 | ✅ [probe](commands/probe/README.md) |
| `internal/commands/transfer` | 整库备份、校验与恢复 | ✅ [transfer](commands/transfer/README.md) |
| `internal/catalog` | 条目、来源、搜索与冲突规则（纯目录） | ✅ [catalog](catalog/README.md) |
| `internal/library` | SQLite 迁移、私有 YAML、会话归属与回收、锁、摘要、事务恢复 | ✅ [library](library/README.md) |
| `internal/managed` | 按 ID 读取并校验受管条目 | ✅ [managed](managed/README.md) |
| `internal/kube` | kubeconfig 解析、合并、引用校验、API 探测 | ✅ [kube](kube/README.md) |
| `internal/backup` | v1、v2 归档格式与校验 | ✅ [backup](backup/README.md) |
| `internal/localfs` | 文件系统基础操作 | ✅ [localfs](localfs/README.md) |

## 补写一页

1. 先读实现和现有测试，确认行为，不要按帮助文字推断。
2. 复制同类页面的结构：语法、选项、行为、输出与退出码、副作用、错误与边界、兼容性、相关文档。
3. 只写稳定、可观察的部分。人读表格和措辞不作为脚本契约；机器协议要单独列出字段和顺序。
4. 更新本页与归属模块的 README，按[开发手册](../development.md#修改与验证)验证。
