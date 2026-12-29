# 0.6.0 迁移前核对记录

## A3：正式基线与旧工作交接

2026-12-28，`v0.5.2`（`d9a8c86b3e00226188ad4d19c902d6aaee3a9738`），干净工作树，Go 1.26.12、darwin/arm64、Apple M4。旧架构快照 `bce6e13` 仅核对 G04–G09，规划来自 `b24637f`。保留补丁的二次读取失败和预览短写测试。

`COVERAGE_BASE=v0.5.1 make coverage benchmark`：批次 `batch-20261228T064112Z-iheeaq1u`，Go 89.78%，综合 91.22%，存储 87.14%，E2E 72.47%（目标 75%）。`BenchmarkLibrary` 的 openClose/version/schema/recover/list100/readDigest/readYAML 分别为 74464/4892/18897/8166/131866/11358/29092 ns/op。单次采样用于定位量级，不单凭耗时波动判定回退。

分别构建两版 `./cmd/kubenav`，以旧版在临时 HOME 导入合成的 `demo` 并切为默认。固定同一库、路径、ID、`NO_COLOR=1`、`TERM=dumb`，按 `en` 和 `zh-CN` 逐项比较退出码、stdout、stderr。各 57 组相同：命令清单、16 组 flags、17 组帮助、4 份 Schema、ls/show/current 两种结构化格式、5 个 getter、prompt、补全、两个 path、`__kn_env` 选择/清空/取消和全局默认删除阻断。全屏交互另看 `native-picker`、`tui-shared`。在线探测走 `probe-loopback`，不将动态耗时作为字节基线。

| `__command_metadata commands` | `flags` 按原顺序，含短选项 | 回归入口 |
| --- | --- | --- |
| backup、edit、ns、path、rm、tui、use | 空 | `cli-lifecycle`、`backup-restore`、`namespace-switch`、`tui-shared`、`native-picker` |
| current | `--get-cluster --get-config-name --get-context --get-namespace --get-user -o --output --schema` | `historical-cli-protocol`、`zsh-sessions-protocol` |
| import | `--all-contexts --context --description --group --legacy --name --no-edit --refresh --remote-path --ssh --tags` | `local-multi-legacy-refresh`、`fake-ssh`、`rejected-imports` |
| ls | `--context --group --namespace -o --output --schema --status --tag` | `TestSchemaOutputContract`、`cli-lifecycle` |
| probe | `--all -o --output --schema --timeout` | `probe-loopback` |
| repair、restore | 分别为 `--from`、`--to` | `TestRepairCancelAndStalePreview`、`backup-restore` |
| run、shell | 均有 `-n --namespace`，shell 另有 `--shell` | `session-failures`、`zsh-sessions-protocol` |
| show | `-o --output --schema` | `TestSchemaOutputContract` |

没有另注册的子命令别名。根入口、帮助语法和隐藏的 `current --prompt` 由 `TestRootCommandRouting`、`TestHelpFlagsTargetKnownCommand` 和历史协议对照覆盖。`kn` 及改名、补全和 `-e` 由 zsh 测试与 `TestShortcutEnvironmentProtocol` 核对。

## A4：依赖、状态与失败路径

按目录统计所有生产 Go 文件，含平台实现，每个文件只计一次。以下为迁移前文件数/行数。共享连接、落盘和界面代码单列。

| 归属 | 基线 | 决策、失败后状态与回归 |
| --- | --- | --- |
| 环境 | `catalog` 4/307、`managed` 1/83、`commands/directory` 2/286，合计 7/676 | `catalog` 的生产消费者为 backup、activation、directory、importconfig、probe、library、managed、terminal。B2 用 `environment/model` 只放纯模型，存储和归档均可引用；`environment` 接收调用方事务，承接 managed 的 Inspect 与 Reconcile；activation、importing、probe、backup 共用，终端只识别条目缺失错误。`TestCatalogShowsCurrentConfigWithoutAdopting`、`TestEditBatchTransaction` 验证查询不接管、批量失败不部分提交。 |
| 激活 | `commands/activation` 5/1162 | 删除、会话、命名空间保留同一协调者。先默认锁再库锁，确认时释放，提交重新核对默认指向、摘要和副本引用。`TestRemovalRechecksSessionCountAndIdentity`、`TestNamespaceRejectsMixedSnapshot`、`TestNamespaceRejectsChangedDigestOnReread`、`session-failures` 验证拒绝后原件不丢、失败副本回收。 |
| 导入 | `commands/importconfig` 8/1373 | `import.go` 616 行，B4 按来源与计划分文件，刷新遵从默认锁→库锁，预览不持锁。`TestImportPlanRejectsAStalePreviewWithoutWriting`、`TestRepairCancelAndStalePreview`、`rejected-imports` 保留旧文件。B4 同步迁入 G04 和 `TestImportResultRequiresSuccessfulTransaction`，事务失败不得发布 ID。 |
| 探测 | `commands/probe` 1/150 | 锁外请求、锁内复核。`TestProbeCancellationAtCompletion`、`TestProbeKeepsResultWhenDiskChangesDuringRequest` 验证取消及过期响应不覆盖新状态，B5 同步迁移批次取消。 |
| 备份 | `backup` 1/390、`commands/transfer` 1/105，合计 2/495 | 合并编排与归档，存储提供一致快照、暂存和发布。`TestRestoreRechecksDestinationAfterConfirmation`、`TestRestorePreservesPreferencesCreatedDuringConfirmation`、`TestSnapshotFormatsAndRestore` 验证目标变化拒绝、偏好保留和旧快照。 |
| 存储 | `library` 10/2387 | `store.go` 798 行，B1 按表结构、记录映射、快照和文件操作分文件，保留事务所有权。`TestStorageCommitFailureRollsBack`、`TestStorageCrashRecovery`、`TestRecoveryBlocksFurtherWritesOnConflict` 验证回滚、恢复与冲突停写。 |
| 共享能力 | `kube` 3/822、`localfs` 2/58 | 保持独立；连接和认证策略随 G05 验证，不与 B1 混合。 |
| 接入 | `terminal` 39/9179 | `locale_zh.go` 619 行为译表，按语言维护。`selector.go` 699、`tui.go` 881、`tui_dialog.go` 771 行分别按筛选与渲染、全屏状态、对话框职责复审。C1 移出 TUI；D1–D3 分批迁移命令，沿用 `TestWriteRequiresCompletePreview`、`TestRemovalPreviewOmitsServerPath`。 |

四份 Schema 与机器输出在 D1 统一迁入 `internal/protocol`，保留同一份模型；参数识别、错误流与帮助仍由命令层处理。`ls/show` 共享目录输出，`current/probe` 独立投影。`show/edit/rm/probe` 使用条目选择，`use/shell/run` 和 `__kn_env` 还要保留选择时的目标身份，采用 CLI 私有选择器，返回结构化条目或切换目标。`ns` 和导入 context 各自保留选择语义。通用渲染按真实调用方提取；禁止子命令导入根注册包。

回退按依赖逆序连同测试、工具及文档一起撤回，不修改用户数据。任一语义变化按[功能保留门禁](task.md#功能保留门禁)暂停该批。
