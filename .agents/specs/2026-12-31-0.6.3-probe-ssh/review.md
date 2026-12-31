# 0.6.3 开发复核

基线 `v0.6.2`，代码截至 `3a3f055`。本地架构复核通过，P0/P1 为 0。最终 PR 评审、CI 批次和覆盖率另记在 [#50](https://github.com/hzhq1255/kubenav/issues/50)，本页不代替发布预检。

## 验收证据

- F01 `3a3f055`：CLI/TUI 新断言在旧展示上失败。修改后双语、60/80/120 列、非 TTY、禁色和回退用例通过。集成测试首次仍匹配旧英文状态，更新单目标和批量断言后 `go test ./tests/integration -run 'Test.*Probe' -count=1` 通过，保留离线列表与历史断言。`probe-loopback` 批次 `batch-20261231T012621Z-v6ah5d68` 通过。
- `compare_probe.py` 使用从正式标签和候选源码分别构建的二进制。回环 TLS 下验证成功、回退成功、全部不支持、401、403、503 各两种格式，stdout、stderr 和退出码 12/12 一致。另对照根帮助、探测帮助、命令和探测选项元数据。匿名、混合 404/410/405 与超时由 `internal/kube` 定向测试覆盖。
- F02 `1b48979`：先复现五组错误链丢失。`TestSSHForegroundFailure`、`TestSSHControlCleanupFailures`、`TestRefreshForegroundFailure`、`TestRefreshReadFailures` 和刷新预览回归通过。前台恢复优先于建连，目录删除优先于代理清理；刷新打开时取消优先，关闭失败时关闭优先。父上下文未取消时，恢复失败伴随子进程取消仍返回来源问题。验证 `errors.Is/As`、安全文本、无可提交计划及关闭次数。前台恢复故障为合成注入。
- `importing`、`interaction` 定向 Race 通过；CLI `TestExitCodePreservesErrorIdentity`、`TestImportStopsBeforePreview`、TUI 及集成 SSH 回归通过。退出码 1/2 与诊断按主因判断。
- F03 `d0a72b5`：独立副本错误接线在旧测试误通过（批次后缀 `z1ajysum`），新 `fake-ssh` 检出认证 stdout（`hbb607dv`）和读取 stderr（`jbtchog_`）。正常基线和开发版通过（`rvekpba7`、`rh9vzmdd`）。仅用模拟 SSH 和合成凭据，独立 PTY 检查双流、终端恢复、回收和写入状态，覆盖确认、拒绝、读取失败。

## 边界

按[架构设计](../../../docs/architecture.md)的包职责和兼容契约，身份提示只在 `interaction` 生成，两端共用。状态筛选、协议投影、历史写入、zsh 及存储格式均未调整。按[编码规则](../../../docs/coding-rules.md)的错误处理要求，SSH 次因留在 `importing` 错误链，沿用原交接、回收和提交顺序。边界脚本通过 45 包，文档检查通过 62 页，Skill 静态检查和校验器 7 项单测通过。

## [PR #51 独立复核](https://github.com/hzhq1255/kubenav/pull/51#issuecomment-8240752271)

`v0.6.2..c4486d1` 有条件通过，P0/P1 为 0。以下补测未改生产代码：

- P2：`internal/importing/plan.go:130–133` 的子进程取消分支在首轮 CI 未命中。补 `TestRefreshConnectCancellation`，验证父上下文仍有效、前台恢复成功时，普通取消和伴随代理清理失败均不返回计划或来源问题。与前台恢复失败、读取失败用例一起通过。
- P3：`tests/e2e-cases.jsonl:9` 原清单只列前台拒绝写入，已同步 F03 的三种结果、双流、终端恢复与回收断言。`fake-ssh` 批次 `batch-20261231T013548Z-yaikm_e_` 通过。

## 0.6.3 发布专项治理 · 治理完成

`v0.6.2`（`1359dd9`）→ `68bf508`，合并提交 `d0d3d21` 与审阅提交的文件树相同。生产代码 5 包、7 文件、增删 83 行，命中 5 包门槛。按生产 Go 文件合计，探测命令与用例 5 文件、435 → 429 行，导入命令与用例 15 文件、1940 → 1972 行。以下各项均保留原包，未新增规模超限项：

- F01：`commands/probe` 和 `tui` 都要输出相同的身份结果，统一调用 `interaction.ProbeIdentityField`，避免分别选择提示和颜色。`interaction` 仍为 16 个生产文件，`tui` 2766 → 2761 行。`common/i18n/zh.go` 769 → 770 行，仅补译文。四包合计 35 文件、4775 → 4778 行。探测判定和历史保存仍归原用例，展示不写库，拆分会分散同一呈现规则。
- F02：`importing` 持有 SSH 控制进程、目录和刷新计划；保留主因与次因必须覆盖前台交还、关闭及刷新返回三个位置。取消或关闭失败时无计划，原有 `storage` 事务和锁顺序不变。F03 只增强外部测试，无新运行时依赖。需要回退时按修复撤销对应代码和断言，无数据转换。
- [独立代理复核](https://github.com/hzhq1255/kubenav/pull/51#issuecomment-8240786575)至 `68bf508`，P0–P3 清零，未解决讨论 0，无变更请求。[PR CI](https://github.com/hzhq1255/kubenav/actions/runs/52879866866) 五项通过，变更块 100%，综合 93.57%（+0.083 个百分点）。E2E 语句覆盖 74.54%，较上版低 0.08 个百分点，组合故障通过 Go 注入覆盖，15 个 E2E 均通过。
- 命令契约、设计、导入模块、README、Skill 正文与排障说明已同步。无新操作步骤、权限或判断规则，保留评测集。L1/L2 通过；仅调整解释文案，未跑 L3 模型评测，本次不分发独立 Skill。发布提交仅更新日志与本记录，最终 SHA、范围和主线检查登记在 [#50](https://github.com/hzhq1255/kubenav/issues/50)。
