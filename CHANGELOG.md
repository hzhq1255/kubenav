# 更新日志

本文件记录 KubeNav 的版本变化。格式参考 [Keep a Changelog](https://keepachangelog.com/)，版本遵循 [语义化版本](docs/release.md)。

## [Unreleased]

### 开发与测试

- 新增 `make check` 和 `make verify`，统一架构、安全、覆盖率、历史兼容和性能检查，补充 SQLite 空间不足与并发切换测试。
- 新增仓库质量工程 Skill，统一校验开发技能和用户技能的引用及评测集。

## [0.4.1] - 2026-12-21

### 变更

- KubeNav Skill 将使用场景、机器输出、安全与恢复、排障说明拆分为独立参考文档。手动更新 Skill 时，请一并复制 `SKILL.md` 和整个 `references/` 目录。
- 安装指南补充了原生 zsh 和 Oh My Zsh 的插件安装、更新备份与卸载步骤。按示例复制插件文件后，移动源码目录不会影响已安装的插件。
- 增加 Bash 和 zsh 的 Oh My Posh 可选配置示例，使用 `kubenav current --prompt` 显示当前环境和命名空间。需要手动接入，插件不会自动修改提示符或主题。

本次更新不改变 CLI、zsh 插件行为、配置库格式或 SQLite 校验规则。已使用 0.4.0 的用户无需迁移配置库。

## [0.4.0] - 2026-12-17

### 升级前必读

- **同步更新二进制和 zsh 插件**，然后新开终端。`kubenav dev` 改为 `kubenav use dev` 或 `kn dev`；`kubenav -e dev` 改为 `kn -e dev`；`kubenav help` 改为 `kubenav --help`。
- **配置库升级**：首次打开旧库时，先在库内 `backups/` 创建并校验 v1 备份，再迁移到 Schema v2。备份含凭据，请妥善保管。旧版不能直接打开 v2 库。回退时保留原库，用旧版将 v1 归档恢复到空目录。会话记录、临时副本和历史备份不进入归档。
- 插件不再包装 `kubenav` 或管理 kube-ps1 提示符。若旧终端仍报 `_get_current_kswtich_cluster_function` 找不到，可在该终端执行 `unset KUBE_PS1_CLUSTER_FUNCTION` 清除失效回调。

### 新增

- zsh 快捷入口支持 `kn -e [NAME|ID]`、`kn --env` 和 `kn --unset`，可用 `KUBENAV_ALIAS` 改名。`kn -e` 只切换当前终端的 `KUBECONFIG`，子进程会继承，`ns` 仍修改共享文件。隔离会话中拒绝这些环境操作。
- `shell NAME` 启动独立交互会话，`run NAME -- CMD ...` 为单次执行创建副本。均支持 `-n`；副本内的 `use`、`ns` 和 TUI 切换不影响全局默认。
- `path [NAME|ID]` 输出当前入口或受管路径。`show`、`current` 支持 `-o json|yaml`，分别返回条目详情和实际生效环境。

### 变更

- 命令选项可放在目标前后。以连字符开头的目标需用 `--` 分隔，例如 `kubenav run -- -name -- CMD`。普通目标使用 `kubenav run NAME -- CMD`。
- 源码构建要求 Go 1.26。Linux 和 macOS 均提供 amd64、arm64 归档，使用纯 Go SQLite。

### 修复

- 交互式 `ns` 拒绝把旧菜单的选择写入已切换或修改的配置。`shell` 编号选择保留后续管道输入。
- 会话标记丢失但仍指向已登记副本时，拒绝切换全局。原地修改副本后仍可安全清理；失效记录不阻塞来源删除。TUI 标明切换范围，`current` 在同一快照读取全局默认和生效环境。
- 旧库升级接管合法的外部修改；取消恢复不升级目标库。已有空库可保留历史迁移备份进行恢复。zsh 保留主命令已有的补全。

## [0.3.1] - 2026-12-15

### 修复

- zsh 插件只接受单个存在的绝对路径作为 `-e`/`use --env` 的 `KUBECONFIG` 目标；二进制返回多行、相对路径或不存在文件时不切换并报告错误。
- zsh 每轮提示符只读取一次实际配置，读取失败时清空显示，连续失败只提示一次。插件设置的 `KUBE_PS1_*` 不再导出到子进程；`KUBECONFIG` 仍会导出。
- `current` 人读详情补充受管条目的「上次探测」状态、版本和时间，并注明是历史记录；`--prompt` 和 `--get-*` 字节不变。

### 变更

- `kubenav help COMMAND` 显示已注册子命令的用法、说明和选项；未知命令退回全局帮助。
- 同步 `current`、`help` 契约，补充 `-e` 的两种形态、选择器按键和提示符变量作用域的说明。

## [0.3.0] - 2026-12-15

### 新增

- `ls` 增加 `--tag`、`--namespace` 和 `--context` 精确筛选，可与 `--group`、`--status` 和搜索词组合。
- `ls -o/--output json|yaml` 输出稳定的条目数组，包含 ID、引用、来源、探测历史和全局默认标记；空结果为 `[]`，便于脚本和 `jq`/`yq`。

### 修复

- 环境选择器区分重名和截断后相同的候选，支持确认前查看完整详情，并标明无效配置；编号菜单只接受当前搜索结果中的编号。
- 选择器统一全屏与编号回退的交互搜索字段，补全 `?` 帮助、`Ctrl-U` 清除、空结果提示和过小终端保护，并按 60/80/120 列重分配摘要。

## [0.2.0] - 2026-12-15

### 新增

- 终端界面设计规范 `docs/design.md`，并在 `AGENTS.md` 要求所有 CLI/TUI 改动遵循统一层级、tokens、断点和可访问性规则。
- `docs/reference` 补齐全部子命令与内部模块的知识库契约页。

### 变更

- 重做全部人类可读 CLI 视图：`ls` 使用响应式低边框列表，`show`/`current` 使用分组键值详情，`probe` 使用结果列表，`import`/`backup`/`restore`/`rm` 使用结构化预览与结果，`help` 按任务分组。
- 重做全屏 TUI：响应式侧栏与目录、快速/完整详情、统一弹窗、确认、错误、忙碌和空状态；窄屏收起侧栏，缩放保留选中 ID、筛选和焦点。
- 统一 60/80/120 列布局、CJK/组合字符字格、`NO_COLOR`/`TERM=dumb`/非 TTY 降级；机器协议与 `-e` 包装载荷保持字节语义。
- `ls` 默认展示名称、命名空间和上次探测，宽屏按预算增加 API 地址、分组和标签；空列自动隐藏，长地址中间省略。
- 人读详情区分隐式 `default` 命名空间；`--prompt`/`--get-*` 等机器输出保持原字节。

### 修复

- 修复窄屏 `ls` 把 `CURRENT` 当作卡片标题、非默认条目也显示「全局默认」的问题。
- 修复 `show` 重复盒框表、`current`/`probe` 排版不一致，以及 TUI 弹窗复用 CLI 文本缓冲导致的结构和宽度问题。
- 保留外部修改接管、探测状态与部分失败、导入依赖和删除引用阻断等既有语义。

## [0.1.1] - 2026-12-14

### 修复

- 受管 YAML 被 `kubens`、`kubectx` 等外部工具修改后，不再拒绝 `use`、`ns`、`probe`、`backup`、`rm` 和刷新：读取时以磁盘当前文件为准，结构有效就更新目录摘要并继续；切换前提示「配置已更新，切换将使用当前文件。」。
- `ns` 在外部修改后覆盖当前 context 的 namespace，并更新摘要；只有文件无法解析或 context 不匹配时才失败。
- `ls`/`show` 不再把结构有效的外部修改标记为「配置无效」。
- zsh 双会话测试改用有界轮询，子会话提前退出时不再让 CI 挂起到超时。
- 测试改用 `__complete` 的 ID/名称协议读取条目，不再解析人读表格。

### 变更

- `ls`/TUI 的中文状态与 `probe` 统一为「可用」；`ls --status 服务可用` 作为旧值继续兼容。
- Release 工作流的发布说明取自 `CHANGELOG.md` 的对应版本段落。

### 新增

- `skills/kubenav/`：面向编码代理的使用说明、安装文档、评测用例和脱敏后的评测归档。
- `docs/` 规格契约与场景手册，以及仓库开发技能 `docs-maintenance`、`architecture-review`。

## [0.1.0] - 2026-12-10

### 新增

- 原生名称优先选择器替换 fzf；宽终端多列表格、窄终端两列，随窗口实时切换。
- `ns` 命名空间切换：服务端列表优先、离线兜底、写回受管条目。
- `probe` 改为 API Server 可用性判定；`SelfSubjectReview` 作为附注列，按 `v1`→`v1beta1`→`v1alpha1` 回退；表格在 TTY 下着色。
- `current --get-config-name`、`--get-context`、`--get-user`、`--get-cluster`、`--get-namespace`。
- 项目更名为 KubeNav，命令改为 `kubenav`；配置目录、库格式与旧环境变量保持兼容。
- 标签触发的 Release 工作流，构建四个平台并发布校验和。

### 变更

- `ls`、`show`、`probe` 使用盒框表格；管道输出保持纯文本，宽度按终端字格计算。
- 配置库支持 `KUBENAV_HOME`（回退 `KSWITCH_HOME`），默认路径不变。
