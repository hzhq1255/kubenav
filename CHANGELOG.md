# 更新日志

本文件记录 KubeNav 的版本变化。格式参考 [Keep a Changelog](https://keepachangelog.com/)，版本遵循 [语义化版本](docs/release.md)。

## [Unreleased]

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
