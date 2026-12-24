# 0.5.0 主线验收

2026-12-24，[总表 #18](https://github.com/hzhq1255/kubenav/issues/18) 的 V01–V10 已合入。基线 `v0.4.5`，以下证据对应 `main@b5bfca8` 及各 PR 的审阅提交，不表示已经发布。

- [主线 CI](https://github.com/hzhq1255/kubenav/actions/runs/51556232954) 五项通过。`quality-ci-51556232954-1`：[冻结清单](plan.md#验收追踪) 10 项需求、13 条验收、204/204 引用通过，0.4.5 回归清单 16/16。自动 E2E 15/15；综合覆盖率 91.04%，E2E 72.68% 高于 70% 下限、低于 75% 目标。四项安全检查通过，未报告安全告警。
- 开发阶段独立 tmux 验收见[终端回归记录](../2026-12-24-terminal-regressions/review.md)和 [#32 正文的「独立代理真实 tmux 证据」](https://github.com/hzhq1255/kubenav/pull/32)。7 条场景分轮复验，不计入自动 E2E。
- 外部验证在 #34 合入后、#35 调整列表前进行。用户用 Go 1.26.12 构建当时的主线，在独立测试库通过 CLI 执行 SSH 导入，终端只提示一次密码，预览确认保存 1 条。两次探测均返回 Kubernetes v1.27.10；身份检查三个版本均为 404，只能确认服务可用。外部环境未验证刷新和取消，这两项另有回环证据。
- 另一授权目标的真实配置经 `v0.4.5` 单独导入隔离库，`5e46e4b` 打开后生成一份迁前归档并保留 ID。探测返回 `service.status=available`、`authentication.status=unsupported`，退出 0，身份未确认。用 `v0.4.5` 将迁前归档恢复至另一空目录，ID、名称、context、命名空间、地址、来源和受管文件字节一致。不是对用户整库原地升级或降级。
- 发布前仍须核实 [#21 的 gosec 原评论](https://github.com/hzhq1255/kubenav/pull/21#discussion_r5031370074)是否为代理代录。已有[修复与复审记录](https://github.com/hzhq1255/kubenav/pull/21#discussion_r5040917855)，若属人工提出仍需原审阅者确认。讨论关闭不代替身份核验。

# 0.5.0 · V05 取消测试同步

基线 `a0fe570`，V05-AC01。结论：通过，P0/P1 为 0。仅修改 `internal/kube/probe_test.go:267–285` 的回环服务时序，不改探测代码、断言或机器协议。依据：[用例质量与隔离](../../../docs/testing.md#用例质量与隔离)。

P2：在 [主线 verify](https://github.com/hzhq1255/kubenav/actions/runs/51508166908/job/159184302734) 中，处理函数调用 `cancel()` 后即返回，HTTP 服务仍可发出空的 200 响应。客户端已得到两个无效响应分类，不能再假定请求被中断。本地旧用例运行 1000 次未复现。现在处理函数在取消后等待测试释放，保证探测返回前不会写响应；先释放再关闭服务，避免清理死锁。

请求中断、各 I/O 边界取消和完整响应后取消三个用例各运行 1000 次、race 各 100 次通过；`go test ./internal/kube -count=1` 和 13 包依赖边界检查通过。保留原 CI 失败记录，修复候选与合并后主线分别验收。

# 0.5.0 · V10 独立会话反馈评审

结论：通过。原独立审阅代理复核实际写入保护及两项测试修订后，P0、P1 为 0。

基线 `a0fe570`，V10-AC01。对照[兼容契约](../../../docs/architecture.md#兼容契约)、[变更完整性](../../../docs/coding-rules.md#变更完整性)和[用例质量与隔离](../../../docs/testing.md#用例质量与隔离)。`activation.Open` 返回的 `SessionCopy` 提供创建副本时的名称和命名空间，登记、回收仍使用原 `library.Lease`。`terminal.launch` 只在 `Start`、`Attach` 成功后向提示流报告进入，`Wait` 后报告返回。没有第二次查库、存储格式或子进程协议改动。

- P1 `internal/terminal/process.go:122–163`：交互 Bash 接管前台后若开启 `stty tostop` 并被杀死，等待进程写返回提示会收到 `SIGTTOU`。隔离 PTY 修前实测挂起、副本残留。现在初始后台作业不提示；每次输出前检查终端属性，启用 `TOSTOP` 或读取失败则跳过。复审指出检查与写入间仍可切换终端属性，故只在实际写入线程临时屏蔽 `SIGTTOU`，写完恢复原掩码，不改全局信号处置或前台归属。`TestShellPromptThreadMask` 修前失败，修后覆盖成功和失败写入及两种初始掩码。
- P2 `tests/e2e_scenarios.py:510–515`：原断言只数提示次数，不能排除提前报告返回。现先在两个子 Shell 执行命令，确认退出前没有返回提示，再验证退出后仅出现一次。
- P2 `internal/terminal/process_test.go:191–215`：测试显式取消继承的会话标记，按值和存在位检查父环境，不用空值代替未设置。

本地 `make check`、依赖边界、定向 Go/race、双版格式及 tmux `zsh-sessions-protocol`、`session-failures` 通过。macOS 隔离 PTY 五种场景均清理副本：普通退出与后台启动返回 37，普通信号终止、预先启用和会话中启用 `tostop` 后的 SIGKILL 均返回 137。Linux amd64 交叉构建不等于实机测试。全量与 CI 另在 PR 记录。

# 0.5.0 · V08 本地导入路径补全评审

基线 `a0fe570`，V08-AC01。结论：通过，原独立代理复核后 P0、P1 为 0。对照[交互规范](../../../docs/design.md)、[变更完整性](../../../docs/coding-rules.md#变更完整性)和[用例质量与隔离](../../../docs/testing.md#用例质量与隔离)。CLI 和 TUI 共用本地候选逻辑，按输入的最后一个分隔符查目录，不清理软链后的 `..`。读取配置、预览和提交仍走原导入用例。未扩展 SSH、zsh 参数、非交互输入或库格式。

- P1 `internal/terminal/import_path_input.go:183–209,389`：粘贴内的换行会提前结束字段。现在完整消费带标记的粘贴，整段拒绝多行或控制字符，避免余量进入确认。真实 tmux 验证多行粘贴后仍能重新补全并取消，不写库。
- P1 `internal/terminal/path_completion.go:43–81`：慢目录同步枚举曾阻塞取消。改为最多一个扫描任务，过期结果丢弃；只显示 16 项，公共前缀仍考虑全部匹配。用可控阻塞、迟到结果和写满的管道验证，未连接实际慢挂载。
- P1 `internal/terminal/import_path_input.go:79–87`：收尾输出预读下一提示，修前真实文件描述符测试将 `ny` 误读为 `y`。改为输出不再读键，真实 tmux 验证答复仍被拒绝，退出 2。
- P1 `internal/terminal/import_path_input.go:22–40`：两个终端分离时曾在另一 PTY 启用粘贴模式。现核对设备身份，不同则走行输入。双 PTY 修前可复现，修后未更改终端属性、未向另一终端发送开关，取消返回 2。
- P2 `internal/terminal/tui_dialog.go:145–151`：无色模式原来丢失选区提示，改用默认色反显。`internal/terminal/path_completion.go:134` 区分家目录和当前目录的 `./~`，临时 HOME 与工作目录分开验证。

依赖边界检查通过。tmux 覆盖中英文路径、空格、多级目录、Esc 和 Ctrl+C 取消，返回 zsh 编辑器前核对 `stty -g`。集成后的全量及 CI 在 PR 记录。

集成复核：`tui_dialog.go:133–185` 保留批量标签冲突时的错误样式和草稿，仅本地导入传入补全器。`tests/report.py:11` 只切换清单，不改阻断规则。原审阅代理复核通过。`make check`、定向 race 和 tmux 批次 `batch-20261224T044431Z-1rnq3pru` 的 `cli-lifecycle`、`tui-shared`、`zsh-sessions-protocol` 通过。

# 0.5.0 · V07 离线 Schema 评审

基线 `9892148`，V07-AC01。结论：通过。原独立审阅代理复核后 P0、P1 均为 0。对照[兼容契约](../../../docs/architecture.md#兼容契约)、[变更完整性](../../../docs/coding-rules.md#变更完整性)和[测试分层](../../../docs/testing.md)。四个入口共用实际 DTO，`current` 按旧映射的键顺序输出。只有终端层依赖反射库，未增加领域依赖、库读取或写入路径。

- P1 `internal/terminal/schema.go:31–52`：处理字面值时，前置错误可能先触发 HOME 读取。`probe --all=bad --schema` 在空 HOME 下修前返回 HOME 错误。改由原命令选项集解析到最后一个候选词，两种顺序均拒绝；`--group --schema` 作为值时，后续错误仍走原中文诊断。`TestSchemaArguments`、`TestSchemaLiteralFlagDiagnostic` 修前失败，修后通过。
- P2 `internal/terminal/schema.go:54`：反射库默认拒绝兼容新增字段。现允许扩展，保留所有必填约束。`TestSchemaOutputContract` 修前失败，修后通过。`probe_test.go:172` 把真实服务和身份输出集合与 Schema 枚举逐项比较，防止漂移。
- P2 `internal/terminal/catalog_output.go:43,51`：补充配置不可读时命名空间为空、代理属于外部依赖的英文说明，未改数据。可空字段的说明从非空分支移到属性上，`null` 同样有说明。

`invopop/jsonschema v0.14.0` 新增四个间接依赖，含 `ordered-map/v2` 引入的 `go.yaml.in/yaml/v4 v4.0.0-rc.2`。原 YAML 编码仍用 `sigs.k8s.io/yaml`。五项公开模块版本的 OSV 查询未命中；临时构建的 `govulncheck` 对照接入前后的模块清单，新增五项，无新增公告。标准库、`x/net` 和 `x/text` 仍有既有命中，不能代替 CI 的安全检查。

`make check`、定向 Go/race、两版 gofmt、`go mod verify` 通过。独立 Python `jsonschema` 4.26 和 PyYAML 6.0.4 在临时 HOME、合成库、回环 API 上检查四份 Draft 2020-12 Schema 及实际 JSON/YAML，包含缺键反例、独立空引用、未探测时间、批量部分失败和 401。先采集 `v0.4.5` 再运行候选，14 组字节一致。外部校验不计入同批自动化引用。最终候选全量和 CI 在 PR 记录。

# 0.5.0 · V09 批量分组与标签评审

基线 `a0fe570`，V09-AC01。结论：通过，原独立审阅代理复核后 P0、P1 为 0。对照[变更完整性](../../../docs/coding-rules.md#变更完整性)、[界面规范](../../../docs/design.md)和[测试分层](../../../docs/testing.md#测试分层)。`terminal` 按 ID 保留勾选快照，预览包含筛选隐藏项。`directory` 复用单项校验和事务，锁内按 ID 比较全部原管理信息，保留最新摘要、历史和 YAML。删除或改名均整批拒绝；未增加命令或改变机器协议。

- P2 `internal/terminal/tui.go:377–399`：36×12 英文界面叠加三种筛选与图例，原测试只剩表头。为焦点行预留空间后，中英文均验证 11 项勾选、10 项隐藏，焦点可见且能取消勾选。
- P2 `internal/terminal/tui_batch_edit.go:121–142`：标签同时增删时返回移除字段并保留草稿。修正后才进入预览，取消不写。
- P3 `internal/commands/directory/edit.go:100–120`：未变化项仍参与冲突复核，但不进入批量写集。`TestEditBatchTransaction/partial` 修前写两条，修后仅一条；整批无变化不写，单项编辑语义不变。

集成 V06 后，首次 `make check` 发现测试夹具缺少新增的探测参数，补入空历史后通过。定向两包 race、双版 gofmt、真实 tmux `tui-shared` 通过。早期长流程模拟输入曾超时，后续含该用例的定向 race 通过。全量及 CI 另在 PR 核对。

# 0.5.0 · V06 离线列表评审

基线 `a3af619`（与 `91ad76b` 同树），V06-AC01。结论：通过。原独立审阅代理已逐项复核，P0、P1 均为 0。对照[包职责和兼容契约](../../../docs/architecture.md)、[变更完整性](../../../docs/coding-rules.md)、[终端设计](../../../docs/design.md)与[测试分层](../../../docs/testing.md)。

- `internal/commands/directory/catalog.go:55–68`：初版会把旧凭据的结论显示在合法外改后的配置上。`TestCatalogAvailabilityAfterExternalEdit` 修前在换 API 和换 token 两例失败，修后损坏优先，摘要变化返回未知。真实临时库验证目录摘要、历史、文件字节不变。`Status()` 仍用于筛选和机器协议。
- `internal/terminal/catalog_list.go:119–120`：无目标的 `probe` 检查当前环境，不一定是列表条目。中英文提示已指定名称或 ID。整表只取一次时间，TUI 和选择器不使用此列。
- `docs/guides/query-and-output.md:94`、`docs/reference/cli/tui.md:22`、`skills/kubenav/references/troubleshooting.md:11`：修正旧列说明、全屏服务状态和匿名身份失败的解释。

`make check` 通过。目录包与终端定向 Go/race 覆盖 24 小时边界、401、60/80/120 列、中英文与非 TTY。隔离环境用 `v0.4.5` 建库，比较全量和带筛选的 JSON/YAML，字节一致 4/4；`probe-loopback` 和 `previous-v2-protocol` 通过。最终全量与 CI 按候选提交在 PR 记录。

# 0.5.0 · V05 探测协议与历史评审

基线 `a971587`，V05-AC01、V05-AC02。对照[架构的切换与状态、兼容契约](../../../docs/architecture.md)、[写入和变更完整性](../../../docs/coding-rules.md)及[验证分层](../../../docs/testing.md)。结论：通过。存储、探测两位原审阅者分别复核，剩余 P0、P1 均为 0。`make check` 退出 0；候选全量验证和 CI 另在 PR 按提交记录。

最后一处 P1 `internal/kube/probe.go:115`：两个响应已解析后才取消，不能仅凭父上下文状态丢弃结果。改为按两端点实际请求和读体错误判定中断。`TestProbeKeepsParsedResponsesOnLateCancellation` 在第二个响应体关闭时取消，修前丢行、修后保留；`TestProbeParentCancellationAtEachIOBoundary` 覆盖四个中断位置。探测包定向 Go 与 race、取消相关用例重复 50 次通过。

`commands/probe.FailureReason` 决定整体成败。终端按已完成行投影，不以认证诊断代替服务状态；`ls --status` 和旧输出字段不变。网络在锁外，回写走库事务，`managed.Reconcile` 接管外改时只使旧结论失效。`library` 区分活动库和逻辑快照，`backup` 选择清单版本，不直接操作 SQL。未增加依赖。依赖检查 13 包、文档检查 44 页、Skill 静态检查及校验器 7 项单测通过。

初审发现（行号按修前位置）：

- P0 `internal/commands/activation/switch.go:308–314,371–387`：软链在加载后切换会把 A 的结果标成 B，内容相同也不能证明 ID 相同。加载前固定目标，按原入口解析相对引用，认领前复查来源。P1 `:281–287`：认领写入失败不能当作库外成功，探测和只读 `current` 分开处理。
- P0 `internal/terminal/catalog.go:78`、`selector.go:374,516`：歧义目标的菜单、列表和详情可能暴露 API 路径；人读选择器只显示 origin，机器输出不变。
- P1 `internal/commands/probe/probe.go:74–86`：等待首次库锁时取消仍可能接管外改。拿锁后和接管发布前复核取消，不能让未发布的接管清除旧结论。
- P1 `internal/terminal/probe.go:84–88`：人读输出可能直接携带下游错误。结果行构造时改用固定诊断。P2 `probe_output.go:84–96`：多项失败时换行被转义。按目标分别渲染，每行仍过滤控制字符。两项定向回归修前失败。
- P1 `internal/commands/probe/probe.go:69`：当前配置读取后、认领前，同 context 的凭据轮换可能让请求和保存使用不同快照。保存时按原入口重新核对实际使用的对象。加载时固定读取目标，先复核所有入选来源再判断是否属于同一条目；混合来源不会跳过受管软链检查。
- P1 `internal/commands/probe/probe.go:92`：指定 ID 从字节解析后未绑定文件目录，相对 CA 和 tokenFile 可能从工作目录读取。改为按受管路径解析，当前配置仍遵循实际入口。合成凭据及替换测试修前失败，修后定向 Go 和 race 通过。
- P1 `internal/terminal/probe.go:84`、`internal/terminal/tui_actions.go:176`：等待保存时的取消丢掉已完成响应。两入口共用 `collectProbes`，区分无结果和未保存，停止后续请求。`TestProbeCancellationBeforeSaveKeepsResponse` 和 `TestTUIProbeCancellationBeforeSave` 修前均失败，修后与请求中途取消、发布后取消、机器输出一起通过 race。
- P1 验证缺口 `internal/library/migration_test.go:186`：候选自造事务不能证明能接管旧版中断现场。用 v0.3.1、v0.4.5 的 `TestStorageCrashWorker` 实际中断（退出 46），验证 partial 回滚、committed 重做和未知令牌拒绝。原始文本夹具仅验证恢复及拒绝迁移；另仅替换旧测试夹具为合法 YAML，保留生产源码和 worker 函数体，核对原版本恢复、迁前 v1 旧版恢复、活动库 v3、ID、字节与摘要。首两轮各 12 项通过。
- P2 `internal/library/migration.go:91`：迁前归档已发布而后续复核失败时，同秒重试可能碰到已有输出。已改为冲突时选空闲后缀，仍独占发布。`TestMigrationBackupPathSameSecond` 覆盖已有文件、悬空软链及路径错误，迁移定向 Go 与 race 通过。
- P2 `internal/library/migration.go:114–119`：备份完成后新增未登记文件仍可能通过升级。已在逐项摘要检查后复核目录清单。`TestMigrationRechecksInventoryAfterBackup` 修前对两个版本均错误升级，修后拒绝、保留文件并可在移走额外文件后重试。

定向复验：`TestProbeCurrentCanceledBeforeAdoption` 覆盖默认锁、库锁和加载后三个时点；`TestProbeEntryCanceledWhileWaitingForLibraryLock` 核对旧摘要和结论保留。`TestProbeReloadDiagnosticKeepsResult` 修前复现刷新错误原文进入弹窗，修后保留实时结果并提示列表可能过时。终端探测、选择器及既有机器字节测试一起通过 race。`probe-loopback` 的四目标进程验收用事件控制刷新：一个正常、一个认证失败、一个损坏、一个在响应期间刷新。只输出三条结果，退出 1，旧结果未写入刷新后的条目。

跨版验证使用临时 HOME 和合成库。v0.3.1、v0.4.5 的正常升级和回退验证包括旧版拒绝 v3 活动库和 v2 归档、候选恢复 v1 归档。旧版可能创建库旁空锁文件，未改变库内数据。三态往返另由 `TestArchiveSnapshotFormats` 覆盖。未使用真实集群。

# 0.5.0 · V04 刷新差异评审

2026-12-24，基线 `e392145`，V04-AC01。对照[架构契约](../../../docs/architecture.md)、[变更完整性](../../../docs/coding-rules.md)和[测试规范](../../../docs/testing.md)。CLI 批次和 TUI 按 ID 刷新共用 `RefreshDiff`；来源读取与确认在锁外，预览和提交依次取全局默认锁与库锁。`library.NewRefreshChange` 把目录摘要与真实回滚原件分开，和新增项一起由一次 `Apply` 发布。未修改机器协议、数据库或归档版本，无新增依赖。

首轮三项 P1 已经原独立审阅者复核，另记录一项 P2：

- `activation.DefaultReferences` 按实际父目录与末级目录项判定影响，区分大小写别名与独立硬链接。悬空软链不引用已验证存在的目标；解析循环等错误则阻断。确认时重查，切换默认后拒绝过期计划。
- `importSnapshot` 在每次事务内只读检查实际配置。合法外改后按磁盘内容去重，不提前接管摘要或清除历史。
- 混合新增和刷新按整批结束后仍保留的摘要去重。`TestRefreshBatchRetainedDigests` 修前六个分支失败，修后覆盖候选顺序互换、另有独立副本和新来源与待写候选相同。
- P2：显式 `--refresh` 即使本批只有新增也会取全局锁，要求可创建默认锁文件。按参数确定锁顺序，避免在库锁中反向取锁。

`make check`、13 包依赖检查、43 页文档校验通过。`go test -count=1 ./internal/commands/importconfig -run 'Test(Refresh|Import)'` 及对应 race 通过；`local-multi-legacy-refresh` 核对预览、取消与确认。SQLite 提交失败和中断回滚由 `internal/library/refresh_test.go` 验证。集成 `ccdde20` 后，`go test -count=1 -race ./internal/library -run 'Test(Repair|ManagedRefresh)'` 通过，确认两条写入路径仍独立。

集成复核：`1ed2bc6` 的隔离测试复现 API 路径外露和预览写出失败后仍提交。修订复用 `kube.ServerOrigin`、`previewWriter`，仅通过 `PathChanged` 提示路径变更。`TestRefreshPreviewHidesServerPaths` 核对混合批次与实际 URL；`TestRefreshRequiresCompletePreview` 验证失败时不消费确认、不改目录与原件。定向 Go、用例层 race 和 44 页文档校验通过。多 context 选择器同样只展示安全地址，TUI 以相同口径匹配唯一的新增条目。选择取消与焦点定向测试通过。独立复核及全量结果见 PR #23。

# 0.5.0 · V03 受管 YAML 修复评审

2026-12-24，基线 `e392145`，V03-AC01、V03-AC02。按[用例与兼容契约](../../../docs/architecture.md)、[写入规则](../../../docs/coding-rules.md)和[失败路径验证](../../../docs/testing.md)核对。CLI `repair ID --from FILE` 与 TUI `F` 共用 `importconfig.PlanRepair`。候选按原 context 固定，合法外改仍留给正常接管。`library` 复核目录和实际摘要，保全原件后走原事务；普通写入没有放宽。没有新增依赖、库版本或归档格式。

独立审阅发现的五项问题已修订，原审阅者复核通过，剩余 P0、P1 均为 0。行级记录和全量结果以 PR 为准：

- 救援副本先同步、回读，再用同目录硬链接独占发布。`TestRepairInterruptedRescueWrite` 模拟中断现场，不等同于真实断电。
- TUI 只用去空白的结果判空，原始路径交给用例。尾空格回归修前选错凭据，修后按实际写入内容核对。
- v1 在事务恢复后复用数据库完整性检查。损坏库回归修前错误放行，修后预览和提交均拒绝；单条修复不要求无关 YAML 完整。普通打开仍须验证迁移备份。
- `kube.ServerOrigin` 限制结构化修复预览和全屏目录、摘要、详情展示。60/80/120 列首屏修前均泄露合成路径，修后不再显示；受管 URL 与 `show -o json` 原值保留。
- `TestRepairRequiresCompletePreview` 分别在救援位置和确认提示写出时注入错误，验证不读取预填的确认、不创建副本、不改原件。

`make check`、13 包依赖检查、44 页文档校验通过。真实 v0.3.1、v0.4.5 合成库演练覆盖取消、确认、原件字节及权限；`historical-cli-protocol` 另固定 v0.3.1 修复、旧版读取及后续迁移恢复。对照 v0.4.5 原 15 条命令与选项元数据不变，仅增加 `repair` 和 `--from`。未连接外部集群。

# 0.5.0 · V01 SSH 认证交接评审

2026-12-23，基线 `40c1094`。按[用例边界](../../../docs/architecture.md)和[安全规则](../../../docs/coding-rules.md)核对：终端层检查前台进程组、暂停和恢复屏幕，`importconfig` 负责 SSH 连接、读取和释放。CLI 与 TUI 共用 `Source.Open`，按 ID 刷新不在库锁内等认证。主文件与引用由同一连接读取，草稿不携带连接进入确认。未改活动库、备份或机器协议，未引入产品依赖。

本地 `make check` 和 `python3 -B tests/ssh_loopback.py` 退出 0。真实 OpenSSH 客户端对隔离 Go 回环服务验证交互导入、刷新、拒绝、取消、主机密钥变化、断连及握手超时，未接触外部主机。终端恢复失败由模拟屏幕测试覆盖。正式外部 sshd 验收另记，不能由回环结果替代。独立审阅结论与修复证据以 PR 行级讨论为准。

## 2026-12-24 · [PR #21](https://github.com/hzhq1255/kubenav/pull/21) 首轮修订

`2d20edc` 的主机信任策略已按需求调整。原 P0 中关于强制已知主机和信任文件只读的两条意见，改按 OpenSSH 原生配置复核：调用方不代答、不覆盖校验策略，不自行编辑或回滚 `known_hosts`。默认配置下必须能拒绝、接受并记住新主机，刷新不重复询问。不能把用户自定义策略下的行为当作默认行为。

进程清理仍是 P0。交互时仅把控制终端借给本次 SSH 前台组；归还后才恢复界面。清理范围包括同组代理，不向调用者进程组或用户原连接发送信号。自行脱离进程组的外部程序不在监管范围。P1 复核覆盖非交互持久连接、父进程终止、选择取消、全屏恢复和客户端选项兼容性。

首轮 CI 的 gosec 无法加载回环夹具。测试模块独立锁定，产品依赖不变。使用仓库固定的 gosec v2.30.0 对修订中的源码副本扫描，包含 `tests/testdata/ssh_loopback.go`，61 个文件，加载错误和高危高置信度命中均为 0。最终复核以候选提交和 PR 讨论为准。

修订工作树的 `python3 -B tests/ssh_loopback.py` 和 `python3 -B tests/e2e.py --case fake-ssh` 均退出 0。`results/batch-20261224T014228Z-4q6t_af2/` 中的 `ssh-loopback-supplemental.log` 是独立回环证据，不计入默认 E2E。CLI、TUI 均验证首次拒绝和接受、刷新不重复询问、密钥变化不覆盖、前台进程组交还和取消清理。TUI 等待错误时还要求匹配弹窗关闭提示，避免命中上一条 CLI 诊断。

# 0.5.0 · V02 来源路径评审

2026-12-23，[PR #20](https://github.com/hzhq1255/kubenav/pull/20)，基线 `25b6aca`。初审 `5d1eacd` 发现 3 项 P0、3 项 P1、1 项 P2。下列修复的逐项复审、最终提交和验证批次记录在原讨论串及 PR 中。

- P0：同一 context 优先匹配已存原始来源，等价拼写存在多个候选时预览及提交均拒绝写入。打开来源时固定入口目录，覆盖 `current/config`、`../current/config` 和 `link/../config` 的目录软链轮换。按 ID 刷新不再次展开远端 `~/`。
- P1：远端来源去除冗余点分量而不折叠 `..`；导入和备份先核对父目录可达性和目录身份；`fake-ssh` 使用真实临时目录解析引用，保留转义与非交互断言。
- P2：本地等价入口的相对认证命令使用一致的路径基准，不执行认证程序。

按[架构边界](../../../docs/architecture.md)与[编码规则](../../../docs/coding-rules.md)核对：`localfs` 只负责文件系统操作，`importconfig` 处理来源，`catalog` 只比较传入值。CLI 和 TUI 仍共用导入用例，提交前锁内重新判定，备份末级拒绝覆盖。未改库、归档、机器协议或 SSH 认证方式。固定的是目录路径，不保证实际目录本身被替换时的快照隔离。

定向回归：`go test -count=1 ./internal/terminal ./internal/catalog` 的 V02 相关用例通过。`python3 tests/e2e.py --case fake-ssh` 修复前等待确认超时，修复后批次 `batch-20261223T100705Z-fzlqy1hn` 通过；替身不代表真实 SSH 验收。

# 0.4.3 修复评审

## 发布候选复审

结论：有条件通过。剩余 P0、P1 均为 0；初审三项 P2 和本次补充的一项目录别名提示问题保留。发布仍须核对候选提交的远端 CI。

2026-12-22，基于 `3f066a8` 复核 F05a 修复。`kube.ParseManaged` 使用 client-go 的文件引用清单，`activation` 从提交时的校验结果取得相对引用标记，CLI 和 TUI 共用入口目录判定。没有新增配置读取、认证程序调用或协议字段。

`TestSwitchNoticeAliasReferenceBase` 修前跨目录相对 CA 一例失败，修后四例通过，含同目录、绝对 CA、无引用对照。独立离线复测：同一配置的两个入口执行 `kubectl config view --flatten` 分别退出 0 和 1；修后 `use` 保持退出 0、stdout 不变，并在 stderr 提醒覆盖。

`make check`、`make test`、`make race` 通过；严格覆盖率检查通过，批次 `results/batch-20261222T100042Z-sr20y1k0` 的 E2E 13/13，综合 90.39%，变更 93.10%。zsh 插桩出现一次元数据写入错误，可能漏计；未插桩的 `zsh -f tests/shell.zsh` 另测退出 0。Skill 的作用域、机器协议及操作步骤不变，L1/L2 通过；不分发 Skill，未运行 L3、L4。

P2 补充：`internal/commands/activation/override.go:19` 比较入口目录的绝对路径。目录本身是软链时，两个目录名可能不同而实际内容相同，保守提示可能多出现一次。后续需区分相对引用含 `..` 时的路径解析语义，再考虑收窄提示。

## PR #15 独立复核

2026-12-22，`ac0b8fe...3f066a8`。初审阻断：首项 F05a 为 P1，其余三项为 P2。依据[冻结条件](issue.md)、[切换与状态](../../../docs/architecture.md#切换与状态)和[终端设计规范](../../../docs/design.md)。

- F05a，`internal/commands/activation/override.go:17`：文件身份相同不保证相对引用的解析目录相同。实测受管 YAML 外部编辑为相对 CA 路径后，显式入口经另一目录软链指向同一文件。全局切换成功且无提示，但离线 `kubectl config view --flatten` 在全局入口退出 0，在显式入口退出 1。建议在已校验的配置含相对引用且解析目录不同的情况下提示核对，保留无相对依赖的同文件别名测试，不为提示额外读取外部凭据。
- F01，`internal/terminal/tui_actions.go:116`：只有准备阶段报错附带重新选择的提示。`internal/commands/activation/switch.go:66` 对副本跳过全局准备逻辑，实测查看后删除只显示条目不存在。全局准备后、提交前删除也会走此分支。建议两阶段统一处理目标消失，并在双进程测试中检查提示。
- F05a，`internal/terminal/switch.go:132`：`kubenav.plugin.zsh:68` 支持自定义快捷键，设为 `knav` 时仍提示 `kn --unset`，可能指向其他命令。建议文案说明使用实际快捷键，不假定子进程能读到父 shell 的别名设置。
- F08，`internal/terminal/tui.go:470`：`internal/terminal/tui_dialog.go:491` 清除读取提示后，60×16 编辑表单仍露出目录的详情、搜索和帮助快捷键，实际输入由表单接收。建议隐藏目录提示或改成表单按键，并覆盖保存、取消后的恢复。

独立复核通过了架构边界、文档、定向竞态测试及双进程 `tui-shared`。在真实 `run` 副本中，展示外部修改后的文件再恢复原内容、或由另一进程删除目标，都拒绝了切换，全局软链和副本内容保持不变。未发现刷新预览目标错配。

完整差异重算本地变更覆盖率 91.49%（含新增文件）。[远端 CI](https://github.com/hzhq1255/kubenav/actions/runs/51017995754) 的 Linux amd64、Go 1.26.0 报告显示综合 90.32%、变更 91.92%。两组数据不跨平台比较。

## 提交前自评

2026-12-22，基于 `66006b3` 的工作区，含未跟踪的新源码及测试。结论：通过。P0、P1、P2、P3 架构发现均为 0。本次不含文档候选和 0.5.0 功能。

## 实现与边界

依据 [架构设计](../../../docs/architecture.md#切换与状态)、[编码规则](../../../docs/coding-rules.md)和[测试规范](../../../docs/testing.md)核对：

- F01：`internal/terminal/tui.go:613` 按 ID 重读，详情和返回后的目录使用同一份数据。`managed.InspectCurrent` 从同一份文件取得详情和摘要，不接管目录记录。`internal/commands/activation/switch.go:85` 复用原有校验，分别在全局提交和 `session.go:182` 的副本事务内复核，不改变锁顺序。普通 CLI 切换仍按原规则接管有效修改。
- F04a：`internal/commands/importconfig/import.go:275` 用刷新决策命中的 ID 取同一事务中的管理信息。两端使用结构化计划，提交仍在锁内重读；没有增加差异字段。
- F05a：`internal/terminal/switch.go:109` 和 `tui_actions.go:99` 共用提示，`activation/override.go` 比较文件身份。多路径不推断实际 context，不读取外部凭据正文，不清除变量。
- F08：`internal/terminal/tui_dialog.go:488` 进入表单时仅清进度文案，任务互斥、取消和写入流程不变。
- 已同步 CLI 和模块契约、索引、架构及更新日志。未改参数、退出码、机器协议、zsh 插件、库和备份格式或依赖。README 和使用 Skill 的操作步骤仍适用。

## 本地证据

Go 1.27.4，darwin/arm64。`make check`、`make test`、`make race` 均退出 0；依赖检查 13 包通过，文档 42 页通过。

- `tui-shared` 通过真实 tmux 与另一 CLI 进程验证前后两次刷新、删除后同名替代及正常切换。`TestSwitchViewedRechecksTargetInBothScopes` 验证拒绝后的全局目标与副本原文不变。
- `TestRefreshPreviewIdentifiesManagedTarget` 修前 CLI 错显源名，修后核对同名多 context 的预览、实际写入和未选条目摘要。`TestSwitchNotice*` 和 `TestTUISwitchReportsOverride` 覆盖覆盖路径、会话、输出流和生效目标。
- `TestTUIEditBusyNotice` 修前中英文 60/80/120×16 均残留加载提示，修后六种组合通过，含保存、取消和读取失败。
- `COVERAGE_DIR=results/coverage-043-local COVERAGE_BASE=v0.4.2 COVERAGE_BASELINE=results/coverage/summary.json make coverage` 退出 0。批次 `results/batch-20261222T085906Z-1fykzkfe`，13/13 通过，含历史协议。报告移至 `results/coverage/043-local/`。Go 88.45%，E2E 75.59%，综合 90.37%，较已有同工具链本机报告高 0.10 个百分点；变更块 91.67% 仅统计已跟踪差异，不含新文件。
- zsh 插桩期间出现 3 次 `coverage meta-data emit failed`，部分进程的覆盖率可能漏计。另用 `CGO_ENABLED=0 GOPROXY=off go build -mod=readonly` 构建临时二进制，`zsh -f tests/shell.zsh` 退出 0。未执行发布预检、远端矩阵或真实集群操作。
