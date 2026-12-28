# 0.6.0 专项架构评审

## B1：存储包与写入边界

2026-12-28，基线 `v0.5.2`（`d9a8c86`），候选为 `refactor/0.6.0-architecture` 工作区。按不识别重命名的生产代码口径，涉及 10 个包路径、40 个文件路径，新增 2,526 行、删除 2,488 行。移动的两端分别计数。命中版本规模和包迁移条件，整版仍处于专项治理中。

### 审阅范围

- 按[包职责与依赖](../../../docs/architecture.md#包职责与依赖)，`internal/storage` 继续独占 SQL 驱动、活动库文件、事务和恢复。归档、环境接管、五个用例包和终端组装只调整包引用；没有保留第二套入口。`check_boundaries.py` 检查 13 个包通过。
- 复用 `bce6e13` 中原库的包内分文件。迁移前 `store.go` 798 行，迁移后 335 行；分出的 `schema.go`、`records.go`、`files.go`、`snapshot.go` 分别负责表结构、记录映射、私有文件和逻辑快照。`transaction.go` 保留提交与回滚。按文件顶层声明对照 `v0.5.2`，忽略包名、导入、独立注释和常量组拆分后，209 项声明一致（含测试）。
- 存储共 14 个生产文件、2,425 行，最大文件 `transaction.go` 443 行。总行数仍触发复审。库锁下必须协调私有文件、数据库和中断恢复；拆成多个写入者会分散同一事务的失败处理，保留一个包。未增设新依赖，未更改路径、权限、表结构、快照版本或锁顺序。
- 其他存量项：`importconfig/import.go` 和 `terminal` 本批只有引用调整。导入计划与来源分文件在 B4 核对，选择器、全屏交互和翻译表按 [A4](baseline.md) 分批复审。

### 兼容与失败状态

按[兼容契约](../../../docs/architecture.md#兼容契约)在临时 HOME 对照 `v0.5.2` 与 B1 二进制。中英文各 57 组退出码、stdout、stderr 逐字节一致。双方均能读取同一活动库，两个方向分别备份并恢复到新目录，条目 ID、名称和受管 YAML 字节一致。

`make check` 首次发现迁移后导入排序不符合 gofmt，格式化受影响文件后通过。覆盖率和性能入口指向 `internal/storage`，保留 `BenchmarkLibrary` 名称便于与历史数据对照。回退本批时同步恢复所有调用方、工具、测试与文档，不改用户库。

## B1 验收

`COVERAGE_BASE=v0.5.2 make test race coverage benchmark` 通过。批次 `batch-20261228T064741Z-n8dubi91`（`d9a8c86` 加工作区差异），E2E 15/15，跳过 0。覆盖率输入 `changes.diff` 与 `git diff --no-renames -U0 v0.5.2 -- cmd internal` 逐字节一致。

- Go 89.78%、综合 91.22%、存储 87.14%、E2E 72.47%，与 [A3 同机采样](baseline.md)显示值一致。工具未自动匹配历史基线。E2E 低于 75% 目标，故障恢复和并发主要由 Go 测试覆盖。
- 变更块 88.60%，低于 90% 目标。按不识别重命名的口径，整个存储实现均算新增，未命中语句集中在 `transaction.go`（40）、`store.go`（23）和 `lease.go`（21）。本批未更改这些逻辑，不通过排除迁移文件或降低阈值消除告警。
- 两次 `benchmark.json` 的 `conditions` 相同。20 个进程场景中位数变化为 −17.3% 至 +13.3%，最大增加为 `import/1`，未超过 20% 告警阈值。7 项存储微基准的分配次数相同。

本批本地架构复核通过，P0/P1 为 0。未进行独立 PR 审阅及整版发布验收。B1 在明确逐批 TDD 流程前已实施，已有迁移前基线和迁移后回归，没有新增约束测试先失败的记录。

## B1 提交后独立评审

独立 general 代理只读审阅 `d9a8c86..2d9ffb0a4ba2ff958f74ef349914f8b2f46880ab`，结论通过。P0/P1/P2 为 0，唯一 P3 为补记候选 SHA，已在此补齐。代理复核了 1,130 项函数记录、存储和恢复边界、测试清单、依赖和文档检查，并确认覆盖率差异文件与提交一致。代理核验了已有运行产物，未独立重跑全量测试、跨版本对照和基准。

## 交接测试清单

`v0.5.2` 和 B1 的 `internal` 测试源码均有 354 个 `Test` 函数和 1 个 `Benchmark`，名称逐项对照无缺失。对照 `bce6e13` 时必须另外保留正式补丁的 `TestNamespaceRejectsChangedDigestOnReread` 和 `TestWriteRequiresCompletePreview` 的短写子用例。以下旧快照新增用例在对应批次迁入，不能用同名测试数量替代行为核对。

| 批次 | 原快照中的用例 | 验收行为 |
| --- | --- | --- |
| B4 | `TestImportResultRequiresSuccessfulTransaction` | 写入失败不返回成功 ID；核对既有 `TestImportFocusWithHiddenAPIPath` 的定位断言 |
| B5 | `TestProbeDiagnosticUsesErrorIdentity` | 诊断按错误身份分类 |
| C1 | `TestSelectorVisualBaseline` | 保留 60、80、120、275 列的禁色文本基线，视觉材料跟随渲染模块 |
| C1 | `TestPickerFitsShortColumnsAndLongTags` | 核对短列、长标签、焦点和列对齐 |

## B2：环境模型与接管

起点 `2d9ffb0`。按不识别重命名的口径，生产代码涉及 12 个包路径、52 个文件路径，新增 846 行、删除 830 行。导入、备份、存储、探测、切换和终端都消费原条目类型，需要同批更新；未引入第二套模型或兼容别名。

### 先测与回归

1. 迁移前在 `catalog`、`managed`、`commands/{directory,activation,probe,importconfig,transfer}` 运行 `go test -count=1`，七包通过。保留只读查询、接管取消、批量编辑和正式替换的既有断言。
2. 扩展 `TestProbeOutcomeLifecycle`，旧模型因 `e.AdoptConfig undefined` 编译失败。新增方法后，`go test ./internal/catalog ./internal/managed -count=1` 通过。迁移后 `go test ./internal/environment/... ./internal/catalog -count=1` 通过。
3. `python3 -B -m unittest discover -s tests -p test_quality.py -k test_dependency_gate` 首次出现六项预期失败。初版校验把合法的 `catalog → environment/model` 也当成外部依赖，修正后通过。生产代码依赖检查通过 13 包。
4. 迁移前后 `internal` 的 354 个 Test 和 1 个 Benchmark 名称逐项一致。按 A3 的合成库和输入，`v0.5.2` 与 B2 在中英文各 57 组输出及退出码上相同。`make check` 和文档检查通过。

### 边界与回退

`environment` 及模型共 6 个生产文件、549 行，`catalog` 剩 1 个导入规则文件、137 行。`storage` 只能引用纯模型作为内部依赖。`environment/config.go` 保留调用方事务，在配置合法且摘要变化时用 `AdoptConfig` 保留服务历史，提交前检查取消；正常查询仍只读。正式替换继续使用 `ReplaceConfig` 清空历史。错误值由 `environment` 唯一定义，切换、编辑和修复保留错误身份。`ImportKey` 改为接收来源值的函数，保留导入来源语义，随 B4 迁入导入包。

规模检查退出 2。`storage`、`terminal` 与 `importconfig/import.go` 的存量超限仍在，本批引用和组装变化未扩大写入或交互职责。回退须连同实体引用、匹配函数、测试和门禁一起恢复，不操作用户库。

### B2 本地验收

`COVERAGE_BASE=2d9ffb0 make test race coverage` 通过，批次 `batch-20261228T082001Z-iseee8ke`（B1 加工作区差异），E2E 15/15，跳过 0。覆盖率差异文件与 B1 到候选的 `cmd internal` 差异逐字节一致。综合 91.23%、Go 89.78%、存储 87.14%、变更块 96.79%，`AdoptConfig` 已命中。E2E 语句 72.45%，低于 75% 目标，较 B1 本地采样低 0.02 个百分点；事务与取消的故障注入仍由 Go 测试覆盖。工具未匹配自动回退基线。本地架构自查 P0/P1 为 0。

### B2 提交后独立评审

独立 general 代理只读复核 `2d9ffb0..b61c3c3c8439735463d2ee371acf8ea6d902be01`，通过。P0–P2 为 0，P3 一项：跟踪同平台 E2E 语句覆盖率，不与 Linux CI 混算。代理独立复跑内部 Go 测试、依赖规则和文档检查，核对覆盖率差异与提交一致；Race、双语历史对照和 E2E 依据已有证据。

## B3：激活与切换

起点 `b61c3c3`。生产范围按移动两端计 3 个包路径、23 个文件路径，新增 1,191 行、删除 1,172 行。`internal/activation` 共 7 个生产文件、1,180 行，最大文件 `namespace.go` 265 行。规模检查退出 2，存量超限项和 B2 一致；`terminal` 只调整引用。

迁移前 `go test ./internal/commands/activation -count=1` 通过。先扩充 `test_dependency_gate`，验证原门禁未拦截 `environment → activation` 和 `activation → commands/probe` 两种禁止依赖。补充规则后，正反例、13 包实际依赖检查和 `go test ./internal/activation -count=1` 通过。

按 G07 的职责划分从 B2 拆出 `default.go` 和 `effective.go`，沿用原切换和作用域判断。保留 `v0.5.2` 的二次读取回归。对照 `bce6e13`，来源变化错误身份与终端诊断在 B5 一并迁入，避免分开修改错误生产者与消费者。`current` 的内部布尔参数沿用正式版。

`remove.go` 的删除提交仍在默认锁、库锁内复核，`session.go` 仍管理副本归属，`namespace.go` 在查询和提交时分别检查目标。终端适配继续负责子进程、标准流与退出码。包内函数和测试按移动前后对照，未改业务判断；354 个测试、1 个基准名称全部保留。与 `v0.5.2` 中英文各 57 组对照一致，`make check` 通过。回退需要一起恢复包路径、组装、测试、依赖规则及契约，不操作默认入口或库文件。

`COVERAGE_BASE=b61c3c3 make test race coverage` 通过，批次 `batch-20261228T083004Z-v2j80p1w`（B2 加工作区差异）。E2E 15/15，跳过 0，含 `namespace-switch` 和 `session-failures`。覆盖率差异文件与候选代码逐字节匹配。变更块 90.44%、综合 91.23%、Go 89.78%、存储 87.14%。E2E 语句 72.45%，低于 75% 目标，与 B2 同机采样一致；工具未自动匹配历史基线。本地架构自查 P0/P1 为 0。

### B3 提交后独立评审

独立 general 代理只读复核 `b61c3c3..26765dd80b03a87b883ed400b4c0e20177299c08`，P0–P2 为 0，P3 一项为跟踪 E2E 语句覆盖率。独立复跑激活、终端、导入测试、依赖和文档检查，核对覆盖率差异与 E2E 产物；Race、完整静态检查及双语对照沿用本地验收证据。允许进入 B4。

## B4：导入、刷新、修复和 SSH

起点 `26765dd`。按移动两端计生产范围涉及 4 个包路径、27 个文件路径，新增 1,642 行、删除 1,704 行。迁移前在 `catalog`、`commands/importconfig` 和 `terminal` 运行导入、刷新、修复及 TUI SSH 特征测试通过。

### 先测与回归

- `TestImportResultRequiresSuccessfulTransaction` 在原实现得到 `事务失败仍返回成功结果: 1, transaction completion failed`。改为断言 ID 后旧接口编译失败。新实现只在外层事务成功后交付 ID；故障注入验证结果语义，不据此推断磁盘回滚。
- 补充三项依赖反例，原门禁漏报 `importing → activation`、`importing → commands/probe`、`environment → importing`。修复后正反例和 12 包实际依赖检查通过。
- 核对跳过项、混合批次顺序、陈旧计划、刷新保留原 ID、隐藏 API 路径及实际落库 ID。复查时纠正了重做计划断言误放在失败分支的问题，重新运行该用例通过。`TestFullscreenTUIAndCLIShareManagementOperations` 增加焦点断言，与隐藏路径用例一起通过定向 Race。
- 原 354 个测试和 1 个基准全部保留，新增事务失败测试。`make check` 通过。与 `v0.5.2` 对照中英文各 57 组退出码和输出一致。

### 职责与回退

`importing` 共 10 个生产文件、1,531 行。原 617 行的 `import.go` 分为来源与草稿（322 行）、计划与提交（315 行）；`decision.go` 保留匹配优先级和去重规则。修复仍交由存储保全原件，SSH 连接、取消与交接边界不变。终端直接使用提交结果，移除提交前后重新查询和猜测 ID 的逻辑。规模检查退出 2，剩余存量超限为 `storage` 和 `terminal`。回退须同时恢复计划接口、CLI/TUI 调用方、包路径和依赖约束，不修改受管库。

### B4 本地验收

最终测试版本 `make test race` 通过。覆盖率阶段 `TestTUISSHImportCancellationStopsRead` 一次未在 3 秒内观察到假 SSH 读取标记，原因未确定。保留原断言与时限，`go test -coverpkg=./... ./internal/terminal -run '^TestTUISSHImportCancellationStopsRead$' -count=5` 及 `COVERAGE_BASE=26765dd make coverage` 完整重跑通过。批次 `batch-20261228T084548Z-za_gqdt6`，E2E 15/15，跳过 0。差异文件与候选代码一致，事务失败分支已命中。综合 91.25%、Go 89.80%、存储 87.14%、变更块 92.07%。E2E 语句 72.41%，较 B3 同机低 0.04 个百分点，低于 75% 目标；工具未匹配自动回退基线。本地自查 P0/P1 为 0。

### B4 提交后独立评审

独立 general 代理只读复核 `26765dd..b7389d8`，允许进入 B5。P0/P1 为 0；P2 一项为假 SSH 启动标记超时，若复发需区分进程启动、来源读取和事件调度；P3 一项为 E2E 覆盖率跟踪。独立运行依赖检查、文档检查、导入、刷新、修复、SSH 和全屏管理定向测试通过。完整 Race、覆盖率、E2E 和双语对照沿用上述记录。

## B5：探测批次、连接和错误诊断

起点 `b7389d8`。生产范围按移动两端计 5 个包路径、11 个文件路径，新增 266 行、删除 229 行。`probe` 共 2 个生产文件、195 行。规模检查退出 2，存量超限仍为 `storage` 和 `terminal`。来源变化的生产者、探测历史复核和终端错误分类需要同批调整。

### 先测与回归

- 在旧 `commands/probe`、`kube` 和 `terminal` 运行探测、命名空间和连接定向测试通过。增加 `TestBatchKeepsCompletedResultsInOrder` 和快照中的 `TestProbeDiagnosticUsesErrorIdentity` 后，缺少 `Batch` 和两个错误值导致编译失败。补齐错误值后，旧文案匹配仍无法正确识别包装错误或拒绝同文案的其他错误。按错误身份分类后中英文断言通过。
- `TestProbeRejectsMissingConfig` 在旧客户端触发空指针。提取共享客户端后返回 `Invalid`。沿用正式版先创建客户端再解析地址的顺序，保留 TLS 和地址同时异常时的诊断优先级；地址解析失败时关闭空闲连接。探测与命名空间各自控制时限，继续拒绝外部认证与重定向。
- 依赖检查先后暴露 4 项和 2 项禁止依赖未被拒绝，补齐门禁后正反例和实际 12 包通过。原 355 个测试与 1 个基准全部保留，新增 4 个测试；加强 `ReadActive` 来源变化和请求快照不一致的错误身份断言。
- `probe.Batch` 复用原有逐项取消判断；请求取消不追加空响应，保存时取消保留已完成响应，单项错误不打断后续目标。终端负责固定文案、结果投影和退出策略。回退须同步恢复错误生产者、诊断、批次调用和两处客户端构造，不改历史数据。
- 定向测试、`make check` 和 `go test -race ./internal/probe -count=1` 通过。与 `v0.5.2` 中英文各 57 组退出码和输出一致。

### B5 本地验收

`COVERAGE_BASE=b7389d8 make test race coverage` 通过，首轮变更块 88.89%。补测缺失 context 和损坏 CA 在探测和命名空间列表中的错误分类后，定向 Race、`make check` 与完整 `make coverage` 通过。最终批次 `batch-20261228T085752Z-ic6i0ur4`，E2E 15/15，跳过 0，含 `probe-loopback`。差异文件与候选代码一致。综合 91.36%、Go 89.92%、存储 87.14%、变更块 91.45%。E2E 语句 72.44%，较 B4 同机高 0.03 个百分点，仍低于 75% 目标。工具未匹配自动回退基线。本地架构自查 P0/P1 为 0。

### B5 提交后独立评审与截止时间修复

独立 general 代理只读复核 `b7389d8..3286abe`，P0/P1 为 0。独立复跑四包定向 Race、依赖和文档检查，核对 `probe-loopback` 产物。P3 延续 E2E 覆盖率跟踪；P2 指出父上下文在批次最后一项到期时会丢失批次错误。

`TestBatchDeadlineDuringLastEntry` 先复现 `calls=[b c] err=<nil>`。批次改为匹配调用方 `ctx.Err()`，不把单项网络超时等同于调用方终止。覆盖最后一项请求未完成及已完成等待保存两种情况。`go test ./internal/probe -cover -count=3`、探测和终端定向 Race 及 `make check` 通过。覆盖率复验再次触发 B4 假 SSH 超时，测试夹具单独处理。

### B4 假 SSH 超时复查与两项修复验收

在覆盖率插桩下重复运行 `TestTUISSHImportCancellationStopsRead`，临时标记显示失败时界面已进入读取状态，目录和来源两个标记均未生成。Go 调用栈停在 `sshRun` 等待进程，子进程 `sh` 已运行 3 秒。未确定系统层阻塞原因。移除临时诊断，改由临时 `ssh` 软链调用测试程序模拟目录、来源与阻塞引用读取。保留真实子进程、原 3 秒时限、Esc 取消和空库断言，不改生产 SSH 实现。

新夹具带 `-coverpkg=./...` 连续运行 180 次通过，与父进程终止用例一起定向 Race 两轮通过。`3351e64` 与夹具改动在同一候选上通过 `make check`、`COVERAGE_BASE=3286abe make test race coverage`。批次 `batch-20261228T091049Z-1q1h5yxx`，E2E 15/15，跳过 0，差异文件与两项修复合计一致。综合 91.36%、Go 89.92%、存储 87.14%、变更块 100%，E2E 语句 72.45% 仍低于 75% 目标。工具未匹配自动回退基线。

### 两项修复独立复核

两位原评审者分别复核 `b7389d8..3351e64` 和 `3351e64..464b677`，均关闭原 P2，允许进入 B6。探测评审者复跑四包定向 Race 56 项及探测包三轮测试；SSH 评审者复跑插桩测试 5 次、定向 Race 两轮，并交叉编译 Linux amd64 测试程序，未在 Linux 运行。P3 继续观察 E2E 覆盖率和高负载下 SSH 测试启动耗时，不延长超时。

## B6：备份与恢复

起点 `464b677`。按移动两端计，生产范围为 3 个包路径、6 个文件路径，新增 115 行、删除 116 行。`backup` 生产文件 2 个、494 行。规模检查退出 2，仍为 `storage` 和 `terminal` 存量超限。本批保留 `New()` 构造归档能力，`NewTransfer(home, store)` 组装用例；归档实现和存储发布逻辑未改。按包名与构造函数归一化后编排源码与原版相同。

迁移前在 `backup`、`commands/transfer`、`storage`、`terminal` 运行备份、恢复、快照、归档和迁移定向测试通过。先将 `TestBackupAdoptsExternalEdit` 切到目标接口，旧代码因 `undefined: NewTransfer` 编译失败。原依赖检查漏报 8 个反向及跨用例依赖；补齐后正反例与 11 包实际依赖检查通过。迁移后定向测试和 `make check` 通过。360 个 Go 测试与 1 个基准逐项保留，另保留测试入口 `TestMain`。

与 `v0.5.2` 中英文各 57 组对照一致。在临时 HOME 和合成库中分别由两版创建备份、对方读取并恢复。首次逐字节比较发现 `configPath` 随恢复目标根路径变化；复验要求该字段和 `path demo` 完全一致，只替换预期根路径后其余 JSON 字节及受管 YAML 均一致。两个方向都验证取消返回 2、确认恢复成功、非空目标拒绝并保留数据。回退须同步恢复旧编排路径、组装与文档，归档和用户库无需转换。

### B6 本地验收

`COVERAGE_BASE=464b677 make test race coverage` 通过，首轮变更块 85.45%。增加 `TestTransferStopsOnStorageFailure` 验证目录读取失败不发布归档，暂存创建失败返回原错误与目标路径且不询问确认。备份包 Race、`make check` 和完整覆盖率复验通过。批次 `batch-20261228T092033Z-l74uhuqf`，E2E 15/15，跳过 0，含 `backup-restore`。覆盖率差异文件与候选一致。综合 91.39%、Go 89.96%、存储 87.14%。变更块 89.09%，未覆盖的三处为 `localfs.Absolute` 解析相对路径时无法取得工作目录的错误返回，低于 90% 目标。E2E 语句 72.46%，低于 75% 目标；工具未匹配自动回退基线。本地架构自查 P0/P1 为 0。

### B6 提交后独立评审

独立 general 代理复核 `464b677..460f6f0`，P0–P2 为 0，允许进入 C1。P3 为基线测试计数，已按测试名复核并更正为 360，新增一项后为 361，另有基准和测试入口。代理独立复跑三包定向测试、四项关键 Race、依赖和文档检查，核对 E2E 产物；完整覆盖率与跨版本恢复沿用本地记录。

## C1a：共享语言、字格与路径能力

起点 `460f6f0`。先分离无界面状态的能力，选择器视觉基线另列 C1b，全屏交互和测试迁移仍由 C1 验收。按移动两端计生产范围为 8 个包路径、41 个文件路径，新增 1,288 行、删除 1,246 行。CLI 和 TUI 同时改用 `common/locale`、`common/render`，路径调用方改用 `common/localfs`。回退须同时恢复三包及其调用方、门禁和契约。

迁移前在终端、备份、导入和激活包运行语言、布局、选择器、路径及预览测试通过。先补 `TestTranslationPreservesCauseAndStatusNames` 和 `TestCellBoundaries`，缺少新接口时编译失败；依赖门禁先出现五项未拦截的反例。迁移后定向测试、13 包依赖检查与 `make check` 通过，保留 361 个原测试并新增两项。`v0.5.2` 中英文各 57 组输出及双向备份恢复通过，按 B6 方式核实目标根路径和文件内容。

规模检查退出 2。`terminal` 减至 37 个生产文件、8,273 行，选择器和全屏大文件随后续批次治理。`common/locale/zh.go` 632 行，包含原有中文映射及其引用的两个旧键，本批保持译文和编译期重复键检查。`storage` 存量规模不变。

`COVERAGE_BASE=460f6f0 make test race coverage` 通过，批次 `batch-20261228T093006Z-ivkow3lg`，E2E 15/15，跳过 0。覆盖率差异文件与候选代码一致。综合 91.40%、Go 89.97%、存储 87.14%、变更块 95.21%。E2E 语句 72.45%，较 B6 同机低 0.01 个百分点，仍低于 75% 目标；工具未匹配自动回退基线。本地架构自查 P0/P1 为 0。

### C1a 提交后独立评审

独立 general 代理复核 `460f6f0..3f588104cdf9b01cb04c823adc436536cfedfc71`，P0/P1 为 0，允许进入 C1b。P2 为编码规则仍将共享翻译归入 `terminal`，已更正职责。P3 为验收产物对应关系：上述批次基于 `460f6f0` 加工作区差异，`git diff --no-renames -U0 460f6f0 3f58810 -- cmd internal` 与 `results/coverage/changes.diff` 逐字节一致。代理独立运行依赖和文档检查、共享包与终端定向测试、激活、备份、导入和终端全包测试；Race、完整覆盖率、双语对照与双向恢复沿用本地证据。

原评审者复核 `3f58810..c34a5f9`，确认两项均已关闭，允许进入 C1b。

## C1b：环境选择器布局和视觉基线

起点 `c34a5f9`。原有 `Picker|Selector` 测试通过后，先引入 `bce6e13` 的四档画面、焦点样式和长标签测试。旧实现中，120、275 列画面与基线不同，空摘要仍有标题，275 列短字段挤占标签空间，中英文焦点名称均缺少下划线。迁入布局并分离摘要与详情面板后，选择器定向测试通过。60、80、120、275 列的四个代码块与历史快照逐字节相同，原有 363 个普通测试全部保留，新增 `TestSelectorVisualBaseline` 和 `TestPickerFitsShortColumnsAndLongTags`。

生产范围 1 个包、3 个文件，新增 300 行、删除 252 行。规模检查退出 2，选择器文件均已低于 500 行；原有 `terminal`、`storage`、`common/locale/zh.go` 仍触发复审。`make check`、47 页文档检查、`v0.5.2` 中英文各 57 组对照通过。回退时同步恢复选择器、测试与相应视觉契约，不涉及用户数据变更。

`COVERAGE_BASE=c34a5f9 make test race coverage` 通过，批次 `batch-20261228T093939Z-yv3_wvja`，E2E 15/15，跳过 0。覆盖率差异文件与候选代码一致。综合 91.42%、Go 89.99%、存储 87.14%、变更块 100%。E2E 语句 72.48%，仍低于 75% 目标；工具未匹配自动回退基线。

### C1b 提交后独立评审

独立 general 代理复核 `c34a5f9..4509acf`，P0–P2 为 0，允许继续全屏迁移。P3 为验收批次归属：该批次基于 `c34a5f9` 加工作区差异执行，双方均已确认 `git diff --no-renames -U0 c34a5f9 4509acf -- cmd internal` 与当批 `results/coverage/changes.diff` 逐字节相同。代理复跑选择器、粘贴、取消及编号菜单测试，核对历史画面、测试清单、依赖、文档和 E2E 产物；完整 Race、覆盖率及双语对照沿用本地记录。

## C1c：全屏依赖

起点 `4509acf`，生产范围为终端包 6 个文件，新增 82 行、删除 27 行。先跑全屏、预览、SSH、探测和切换定向测试，再把原测试构造入口改为 `tuiBackend`，旧实现因 `a.tuiBackend undefined` 编译失败。迁移后相同定向测试通过，365 个普通测试、基准和 `TestMain` 逐名保留。与 `v0.5.2` 双语各 57 组对照通过。

`terminalUI` 只保留全屏所需接口和设置。探测使用 `probe.EntryProber`，会话仅暴露 `Scope()`，SSH 交接仍在操作时检查终端及前台进程组。界面共用探测诊断和切换提示。规模检查退出 2，`terminal` 40 个生产文件、8,376 行；全屏包及其测试继续由 C1 迁移。回退时一起恢复构造入口、共享函数和测试调用，无数据转换。

`make check` 和 `COVERAGE_BASE=4509acf make test race coverage` 通过。批次 `batch-20261228T094926Z-8y2b5xa0` 基于 `4509acf` 加工作区差异执行，覆盖率差异文件与候选代码逐字节一致。E2E 15/15，跳过 0。综合 91.42%、Go 90.00%、存储 87.14%、变更块 91.38%。E2E 语句 72.50%，低于 75% 目标；工具未匹配自动回退基线。

### C1c 提交后独立评审

独立 general 代理复核 `4509acf..10ee5ff`，P0/P1 为 0，允许继续。代理复跑终端及探测定向测试、依赖、文档和规模检查，核对测试清单、E2E 产物及覆盖率差异与提交一致。P3 为规模口径：`scope.py --worktree` 退出 2，报告工作区存量超限；`scope.py --from 4509acf --head 10ee5ff` 退出 0，生产增删 109 行，无新增触发项。

P2 为缺少 SSH 交接资格动态变化的回归。`TestTUIRechecksSSHForegroundForEachRead` 用同一个全屏实例依次模拟本地读取、后台 SSH、前台 SSH、退回后台 SSH 和本地读取。逐次核对是否注入交接回调、读取次数和前台判断次数，不实际连接 SSH。

新测试与 `TestTUISSH*`、`TestSSHChoiceCancellation` 定向 Race 两轮及 `make check` 通过。此次仅补特征测试和评审记录，生产实现未变，未重新采集完整覆盖率。

原代理复核 `10ee5ff..5642eb3`，独立复跑新增测试 Race 两轮与两种规模检查，关闭 P2、P3。

## C1d：共享呈现与本地路径补全

起点 `5642eb3`。CLI 本地路径编辑和选择器面板都使用原 `tuiNote`，本地路径输入与全屏弹窗还共用一个扫描名额。将两端共用的提示、样式角色、显示文本和路径候选提取到 `internal/presentation`，以便全屏迁出时保留同一补全器。输入、绘制、终端模式切换仍归各自界面。回退时需同步恢复所有调用方及门禁，无用户数据转换。

生产范围 2 个包、29 个文件，新增 759 行、删除 719 行，触发专项复审。`scope.py --worktree` 退出 2，仍为 `terminal`、`storage` 和中文映射文件的存量问题。迁移前路径输入定向测试通过，新增 `TestSharedPathCompletionSlot` 时缺少目标接口，依赖门禁漏报 6 项反例。迁移后路径、选择器定向测试、路径定向 Race、14 包依赖检查与正反例通过。原有 366 个普通测试、基准和 `TestMain` 全部保留，迟到结果测试随补全器迁移。与 `v0.5.2` 中英文各 57 组输出对照通过。首次 `make check` 检出一行闭包需重新排版，按项目工具链格式化后通过。

`COVERAGE_BASE=5642eb3 make test race coverage` 通过。批次 `batch-20261228T100146Z-8hug_qm9` 基于 `5642eb3` 加工作区差异执行，差异文件与格式化后的候选逐字节一致，覆盖率记录包含 `tui_dialog.go:756–758` 的多行闭包。E2E 15/15，跳过 0。综合 91.48%、Go 90.05%、存储 87.14%、变更块 94.75%。E2E 语句 72.48%，低于 75% 目标；工具未匹配自动回退基线。

### C1d 提交后独立评审

独立 general 代理评审 `5642eb3..415a14a`，P0/P1 为 0。代理核对生产职责、测试保留和显示文本，独立复跑依赖、文档、路径补全与取消定向 Race；完整测试、覆盖率和跨版本对照沿用本地记录。

- P2：根命令包、子包和共享呈现依赖漏检。新增反例先复现 9 项失败，再按包路径段检查。共享呈现的项目内依赖限自身及 `common` 的翻译、字格和路径能力。修复后正反例与 14 包检查通过。
- P2：补充 `TestCLIAndTUIShareLocalImportPathSlot`。串行占用共享补全器，分别经过 CLI 终端读取和全屏导入弹窗，均须显示扫描占用并保留输入，结束后恢复补全器。两包路径相关测试打乱顺序运行 Race 四轮通过。
- P3：E2E 语句覆盖率告警保留。该批 `e2e.out` 中扫描名额忙、无效路径文本、家目录展开等分支未命中。慢扫描及前台输入时序由可控扫描器和模拟终端验证，常规 E2E 没有注入阻塞的挂载点。此次仅修改门禁、测试和记录，未重采完整覆盖率。

原代理复核 `415a14a..ee937db`，重跑依赖门禁、实际依赖检查和双入口共享扫描 Race 两轮，确认两项 P2 已关闭，P3 继续跟踪。

## C1e：两端共用的交互步骤与字段

起点 `ee937db`。按 Go 符号引用核对两端调用：全屏和 CLI 共用来源选择、管理信息、探测诊断及详情字段，这些代码直接使用业务数据类型。为保留 C1d 的呈现包约束，单独提取 `interaction`，只接收结构化数据、用例接口和回调。纯文本折行和禁色判断放回 `presentation`。CLI 参数、命令组装和全屏状态均未迁入。回退须同时恢复两包、终端调用、测试和门禁，无数据转换。

生产范围 3 个包、40 个文件，新增 1,047 行、删除 932 行，触发专项复审。`interaction` 10 个生产文件共 631 行。`scope.py --worktree` 退出 2，终端包 38 个文件共 7,602 行，全屏两个大文件留在 C1 迁移时拆分。迁移前终端全包通过；先迁测试，旧代码缺少 `internal/interaction`，门禁漏报 7 项反例。迁移后全屏定向、15 包依赖检查、`make check`、49 页文档与 `v0.5.2` 中英文各 57 组对照通过，368 个普通测试、基准和 `TestMain` 逐名保留。

`COVERAGE_BASE=ee937db make test race coverage` 通过。批次 `batch-20261228T101804Z-qoexjcqr` 基于 `ee937db` 加工作区差异执行，覆盖率差异文件与候选代码逐字节一致。E2E 15/15，跳过 0。综合 91.49%、Go 90.07%、存储 87.14%、变更块 97.10%，`interaction` 综合 94.2%。E2E 语句 72.52%，仍低于 75% 目标；工具未匹配自动回退基线。

独立复核 `ee937db..e44a662`：无 P0/P1，允许继续。P2：原有 `CollectImport` 在选择错误和关闭错误并发出现时只返回关闭错误。本轮保持清理失败的可见性，双重错误的优先级和身份保留另行评估。P3：全屏迁移须保留 SSH 信号监听的释放、交接与恢复时序。

## C1：独立全屏包

起点 `e44a662`。迁移前终端全包与定向 Race 已通过。先加入 TUI 依赖反例，复现协议和 Cobra 两项漏报；先移动状态测试，缺少 `terminalUI` 等声明时编译失败。迁移后 16 包依赖检查、正反例、两个入口全包、`make check` 和 `v0.5.2` 双语各 57 组对照通过。

生产范围 2 包、22 个文件，新增 2,734 行、删除 2,647 行，触发专项复审。`scope.py --worktree` 返回 2。终端降至 4,964 行、33 个文件。全屏 2,725 行、13 个生产文件，最长 369 行。原两个大文件按目录、导航、弹窗、输入、菜单、元数据和任务拆分。它们通过同一事件循环修改焦点、任务和页面状态，保持包内私有；业务判定、共用交互和呈现已有独立归属。终端检查启动条件并注入前台检查及恢复函数；全屏在 SSH 读取结束时 `defer stop()`，独立处理屏幕暂停和恢复。回退需同时恢复两包、测试、门禁与文档，无数据转换。

原 368 个普通测试中 367 个保留原名。`TestCLIAndTUIShareLocalImportPathSlot` 拆为 `TestCLIUsesSharedLocalImportPathSlot` 和 `TestTUIUsesSharedLocalImportPathSlot`，两个测试进程各自占用同一生产补全器再验证入口提示。探测诊断两项、删除预览一项分别保留两端断言，合计 372 个普通测试、1 个基准。两包各有 `TestMain` 用于假 SSH 子进程。全屏私有状态测试通过外部测试包注入真实 `terminal.Execute`；模拟屏幕使用测试组装，中文工作流显式传入中文，默认语言文件初始化另由终端设置测试验证。

`COVERAGE_BASE=e44a662 make test race coverage` 通过，批次 `batch-20261228T103414Z-7b9n59ki` 基于 `e44a662` 加工作区差异，覆盖率差异与暂存代码逐字节一致。E2E 15/15，跳过 0。综合 91.48%、Go 90.02%、存储 87.14%、变更块 95.42%、全屏包综合 95.5%。工具未匹配自动基线；相较 C1e 综合下降 0.01 个百分点、Go 下降 0.05 个百分点，E2E 语句保持 72.52%，低于 75% 目标。

独立评审 `e44a662..add9eb0`：无 P0/P1，认可全屏共享事件循环与状态的单包边界。P2 指出模拟屏幕绕过生产组装；新增 `TestTUIBackendUsesTerminalSettingsAndStreams`，从默认设置读入中文，检查 `app.tuiBackend()` 的语言传递、SSH 回调和输入输出重定向。P3 的单元素诊断循环改为直接断言。定向 Race 两轮、`make check` 通过。首次伪终端验证在执行器中超时，改用独立 Python 进程创建控制终端并运行编译后的测试，验证通过。仅改测试和记录，未重采覆盖率。
