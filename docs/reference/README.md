# 规格契约索引

> 核对基准：2026-12-31 / 0.7.0 Aurora 交互与探测进度

本目录记录 KubeNav 当前的对外行为边界。规则来源是[架构设计](../architecture.md)，实现细则见[编码规则](../coding-rules.md)。

## 子命令

| 命令 | 用例包 | 契约页 |
| --- | --- | --- |
| `backup` | `commands/backup`、`backup` | ✅ [backup](cli/backup.md) |
| `current` | `commands/current`、`activation` | ✅ [实际环境与全局默认、来源引用和探测历史](cli/current.md) |
| `edit` | `commands/edit`、`environment` | ✅ [edit](cli/edit.md) |
| `repair` | `commands/repair`、`importing` | ✅ [修复损坏条目](cli/repair.md) |
| `import` | `commands/import`、`importing` | ✅ [路径补全、批量导入进度与刷新差异](cli/import.md) |
| `ls` | `commands/ls`、`environment` | ✅ [名称消歧、离线可用性、筛选与机器输出](cli/ls.md) |
| `ns` | `commands/ns`、`activation` | ✅ [ns：作用域、初始焦点与提交复核](cli/ns.md) |
| `probe` | `commands/probe`、`probe` | ✅ [探测进度、结果布局、身份检查与机器输出](cli/probe.md) |
| `restore` | `commands/restore`、`backup` | ✅ [恢复目标与条目样例](cli/restore.md) |
| `rm` | `commands/rm`、`activation` | ✅ [rm：删除预览脱敏与确认](cli/rm.md) |
| `show` | `commands/show`、`environment` | ✅ [show](cli/show.md) |
| `tui` | `commands/tui`、`commands`、`tui` | ✅ [全屏管理、表单详情、批量编辑与目录重读](cli/tui.md) |
| `use`、裸 `kubenav`、zsh `kn` | `commands/use`、`activation` | ✅ [切换结果、过期选择与终端覆盖提示](cli/use.md) |
| `shell` | `commands/shell`、`activation` | ✅ [独立会话提示、原地切换、编号选择与输入继承](cli/shell.md) |
| `run` | `commands/run`、`activation` | ✅ [run：精确匹配与命令分隔](cli/run.md) |
| `path` | `commands/path`、`environment`、`storage` | ✅ [path](cli/path.md) |
| `--help`、`--schema`、`__complete`、`__command_metadata` | `internal/commands`、`internal/commands/zsh` | ✅ [帮助、离线 Schema 和补全](cli/help.md) |

## 模块

| 包 | 职责摘要 | 契约页 |
| --- | --- | --- |
| `cmd/kubenav` | 进程入口，只做参数传递和退出码 | ✅ [cmd](modules/cmd.md) |
| `internal/wiring` | 活动库、迁移备份回调与业务用例组装 | ✅ [wiring](modules/wiring.md) |
| `internal/settings` | 解析配置目录和活动库路径，读取和初始化语言偏好 | ✅ [settings](modules/settings.md) |
| `internal/commands` | 命令和全屏依赖组装、根注册与分派、语言加载例外、离线 Schema 请求识别、帮助与补全元数据、诊断和退出码 | ✅ [commands](modules/commands.md) |
| `internal/commands/ls` | 列表查询、人读排版与机器输出分派 | ✅ [ls](cli/ls.md) |
| `internal/commands/show` | 条目选择、详情排版与精确查询 | ✅ [show](cli/show.md) |
| `internal/commands/current` | 生效配置详情排版、单字段、提示符与机器输出 | ✅ [current](cli/current.md) |
| `internal/commands/path` | 默认入口和只读路径查找 | ✅ [path](cli/path.md) |
| `internal/commands/edit` | 元数据编辑、差异预览、确认与结果排版 | ✅ [edit](cli/edit.md) |
| `internal/commands/rm` | 引用检查、删除预览、确认与结果排版 | ✅ [rm](cli/rm.md) |
| `internal/commands/backup` | 归档路径与备份结果排版 | ✅ [backup](cli/backup.md) |
| `internal/commands/restore` | 恢复目标、预览排版与确认、结果提示 | ✅ [restore](cli/restore.md) |
| `internal/commands/repair` | 修复计划、预览排版与确认、结果输出及错误分类 | ✅ [repair](cli/repair.md) |
| `internal/commands/import` | 来源参数与菜单、上下文多选、导入与刷新预览、确认和结果计数 | ✅ [import](cli/import.md) |
| `internal/commands/probe` | 探测目标选择、批量进度、结果排版、机器输出与逐项诊断 | ✅ [probe](cli/probe.md) |
| `internal/commands/use` | 默认入口、作用域、目标切换和结果提示 | ✅ [use](cli/use.md) |
| `internal/commands/zsh` | 当前终端变量操作与条目补全 | ✅ [zsh 机器协议](cli/help.md#机器协议) |
| `internal/commands/ns` | 命名空间直接切换、菜单选择和结果提示 | ✅ [ns](cli/ns.md) |
| `internal/commands/shell` | 会话作用域、目标选择和交互程序 | ✅ [shell](cli/shell.md) |
| `internal/commands/run` | 精确目标与子进程参数分隔 | ✅ [run](cli/run.md) |
| `internal/commands/tui` | 全屏命令参数、交互终端检查与启动 | ✅ [tui](cli/tui.md) |
| `internal/cli` | 通用命令声明和语法错误 | ✅ [cli](modules/cli.md) |
| `internal/cli/output` | 格式解析、结果与提示分流、短写和预览检查 | ✅ [CLI 输出](modules/cli-output.md) |
| `internal/cli/view` | CLI 人读排版与终端能力 | ✅ [CLI 排版](modules/cli-view.md) |
| `internal/cli/console` | 行式提问、确认、管理信息表单、限制预读、本地路径编辑与 SSH 终端交接 | ✅ [CLI 控制台](modules/cli-console.md) |
| `internal/cli/process` | 隔离子进程、信号、会话提示与退出状态 | ✅ [CLI 子进程](modules/cli-process.md) |
| `internal/cli/selector` | 环境和命名空间选择、编号回退、候选刷新与目标快照 | ✅ [CLI 选择器](modules/cli-selector.md) · [环境选择器视觉基线](modules/cli-selector/visual/selector.md) |
| `internal/protocol` | 机器字段、JSON/YAML 编码与离线 Schema | ✅ [protocol](modules/protocol.md) |
| `internal/tui` | 全屏状态、交互与任务 | ✅ [tui](modules/tui.md) |
| `internal/presentation` | 共用提示、样式角色和显示文本处理 | ✅ [presentation](modules/presentation.md) |
| `internal/ui/completion` | 本地路径候选、异步扫描与取消 | ✅ [completion](modules/completion.md) |
| `internal/interaction` | 导入选择、详情与预览字段、删除引用提示、切换提示、探测筛选与诊断 | ✅ [interaction](modules/interaction.md) |
| `internal/activation` | 生效环境、全局/会话切换、删除、命名空间 | ✅ [activation](modules/activation.md) |
| `internal/environment` | 目录、搜索、编辑、校验与接管 | ✅ [environment](modules/environment.md) |
| `internal/importing` | 来源读取、去重、刷新、修复与提交 | ✅ [importing](modules/importing.md) |
| `internal/probe` | 探测判定、取消与历史保存 | ✅ [probe](modules/probe.md) |
| `internal/storage` | SQLite 迁移、私有 YAML、会话归属与回收、锁、摘要、事务恢复 | ✅ [storage](modules/storage.md) |
| `internal/environment/model` | 环境实体、元数据及状态转换 | ✅ [model](modules/model.md) |
| `internal/kube` | kubeconfig 解析、合并、引用校验、API 探测 | ✅ [kube](modules/kube.md) |
| `internal/backup` | 整库备份、恢复与 v1、v2 归档校验 | ✅ [backup](modules/backup.md) |
| `internal/common/errs` | 公开诊断、原因链与主错误 | ✅ [errs](modules/errs.md) |
| `internal/common/i18n` | 语言选择、固定模板与语境翻译 | ✅ [i18n](modules/i18n.md) |
| `internal/common/render` | 字格、折行与裁剪 | ✅ [render](modules/render.md) |
| `internal/common/localfs` | 文件系统基础操作 | ✅ [localfs](modules/localfs.md) |

## 补写一页

1. 先读实现和现有测试，确认行为，不要按帮助文字推断。
2. 复制同类页面的结构：语法、选项、行为、输出与退出码、副作用、错误与边界、兼容性、相关文档。
3. 只写稳定、可观察的部分。人读表格和措辞不作为脚本契约；机器协议要单独列出字段和顺序。
4. 在本页状态列改为 ✅，并在[文档入口](../README.md)的维护流程下运行链接与索引检查。
