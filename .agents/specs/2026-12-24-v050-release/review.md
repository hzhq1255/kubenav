# 0.5.0 发布文档评审

范围：相对 `c9d38df` 核对发布说明、架构与 CLI 契约、场景手册、安装与恢复说明。安全依赖升级单独在 [#33](https://github.com/hzhq1255/kubenav/pull/33) 评审。

**文档变更通过，未发现 P0/P1。** 没有新增调用、写入入口、格式或机器字段。按[兼容契约](../../../docs/architecture.md#兼容契约)核对以下边界：

- `internal/library/store.go` 的普通打开会迁移旧库。安装检查使用离线 Schema；旧版恢复使用迁前 v1 归档和另一空目录，不承诺恢复升级后的变更。
- `internal/commands/directory/catalog.go` 检查文件，不接管外改；`internal/commands/transfer/transfer.go` 生成快照前可通过 `managed` 接管合法修改。损坏条目走修复预览，不把恢复归档当成原地修复。
- `internal/kube/probe.go` 与 `internal/terminal/probe_output.go` 分别核对服务、身份和整体结果。手册区分查询历史与实际发起请求，批量探测要求全部目标授权。
- `kubenav.plugin.zsh` 只在当前 zsh 导出或清除环境覆盖；普通切换和隔离会话按原有边界说明。未更改插件或补全协议。

示例使用隔离库、回环地址和干净 zsh 验证。合成场景不替代授权环境的 SSH、集群探测、旧库迁移与回退验收。最终候选、检查命令和逐行复核见发布准备 PR；本记录不授权打标。
