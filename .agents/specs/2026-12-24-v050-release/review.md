# 0.5.0 发布文档评审

范围：相对 `c9d38df` 核对发布说明、架构与 CLI 契约、场景手册、安装与恢复说明。安全依赖升级单独在 [#33](https://github.com/hzhq1255/kubenav/pull/33) 评审。

**复核通过。** [#34](https://github.com/hzhq1255/kubenav/pull/34) 初审发现 1 项 P1、2 项 P2。`db7e64c` 修订目标补全、外改接管和历史保存说明；原审阅代理复核 `ea8eacc` 后三串均解决，[CI 通过](https://github.com/hzhq1255/kubenav/pull/34#issuecomment-8025612487)，合并为 `5e46e4b`。没有新增调用、写入入口、格式或机器字段。按[兼容契约](../../../docs/architecture.md#兼容契约)核对以下边界：

- `internal/library/store.go` 的普通打开会迁移旧库。安装检查使用离线 Schema；旧版恢复使用迁前 v1 归档和另一空目录，不承诺恢复升级后的变更。
- `internal/commands/directory/catalog.go` 检查文件，不接管外改；`internal/commands/transfer/transfer.go` 生成快照前可通过 `managed` 接管合法修改。损坏条目走修复预览，不把恢复归档当成原地修复。
- `internal/kube/probe.go` 与 `internal/terminal/probe_output.go` 分别核对服务、身份和整体结果。手册区分查询历史与实际发起请求，批量探测要求全部目标授权。
- 在隔离 zsh 中调用 `kubenav.plugin.zsh` 注册的补全函数。用 v0.4.5 导入一个合成条目后，`kn --help` 和顶层命令补全未触发迁移，`kn` 的目标补全生成了 `pre-migration-v2-*.tgz`。因此先确认迁移再检查目标补全。未更改插件或补全协议。

示例使用隔离库、回环地址和干净 zsh 验证。后续授权环境验证和发布前待核事项见[主线验收](../2026-12-22-ssh-import/review.md#050-主线验收)。本记录不授权打标。
