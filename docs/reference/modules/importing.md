# `internal/importing`

> 核对基准：2026-12-31 / 0.6.3 SSH 组合错误与刷新取消

导入来源读取、单 context 转换、预览规划、按稳定 ID 刷新和提交。`import` 与 TUI 来源刷新共用这一套流程；SSH 读取也在这里实现。

`Repairer.PlanRepair` 按完整 ID 校验损坏原件，复用本地来源解析并固定候选。`RepairPlan.Preview` 只提供展示字段；`Commit` 交给 [storage](storage.md) 复核目录与磁盘摘要，先保全原件再替换。正常接管摘要不走[修复](../cli/repair.md)。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 识别本地文件、旧 `config-*` 和 SSH 来源 | 解析 CLI 选项、选择菜单或渲染预览 |
| 读取来源、列出 context 及其配置问题 | 探测集群、保存探测历史或切换环境 |
| 生成可移植的单 context 配置和摘要 | 直接打开数据库；只通过库事务或修复专用接口 |
| 规划新增、跳过、刷新和不变，并给出原因 | 决定退出码、颜色或字段顺序 |
| 预览后重新计算决策并提交变更 | 保留来源文件或自动修复它们 |

## 边界与不变量

- **导入规划与查询顺序无关。** `planImport` 先按 ID 排序已有条目，再按输入顺序给出决策；同批重复摘要归为跳过，同 API 地址只作为预览提示，不参与写入判定。
- 同一 context 优先匹配原始来源 `ExactSource`，没有命中时才考虑等价的旧来源标识。`importKey` 忽略重复分隔符、`.` 和绝对路径根部的 `..`，保留其他 `..`。同一匹配键命中多个条目时报错，不按 ID 顺序猜选。目录等价性由来源读取层判断，`decision.go` 不访问文件系统。
- **只在事务成功后返回 ID。** `ImportResult.IDs` 按预览顺序包含新增 ID 和刷新保留的原 ID，跳过和不变项不计入。即使 `Apply` 成功，外层事务返回错误时结果也为空。

- **凭据留在用例层。** `OpenSource` 只向界面提供 `SourceContext`（名称、是否来源当前 context、`kube.Details`、问题）；原始 `*api.Config` 和候选 YAML 不导出。
- **来源不被改写。** 本地文件、旧 `config-*` 和远端文件只读；导入只生成库内受管 YAML。
- **来源标识与读取路径分开。** 本地含 `..` 时，只有确认入口目录与清理后的目录相同才提供兼容标识，已存原始来源优先。SSH 仅在用户输入时展开 `~/`。来源比较使用 `decision.go` 中的 `importKey`，刷新旧条目不猜测原来已经丢失的路径分量。
- **固定本次入口目录。** 主文件和相对引用共用打开来源时确定的物理目录。SSH 除绝对根目录外，先用 `cd -P` 和 `pwd -P` 确认入口目录；裸文件名和 `~/config` 也要确认登录目录。拒绝非规范绝对路径或多行响应。此操作不锁定外部文件，也不解析末级文件软链来改变引用基准。
- **单 context 才入库。** 每个选中 context 经 `kube.Single` 内嵌 CA、证书、私钥和 token 文件，拒绝不可读引用、无效引用和超过 16 MiB 的内容。SSH 来源的相对 `exec` 命令另有可移植性限制，见下。
- **默认名称可覆盖。** 未提供名称时使用来源文件名；一次选择多个 context 时追加 `/context`。新增条目在提交前再次校验名称。
- **按提交后保留的内容去重。** 决策委托 `planImport`：来源和 context 相同才可能刷新；已刷新的目标按候选摘要、其余合法配置按磁盘摘要判断重复，不在预览时改写目录；来源变化但未刷新为“不变，需要刷新”。同 API 地址只用于预览提示。
- **刷新绑定稳定 ID。** `PlanRefresh` 按 ID 读取并校验受管文件，不在预览时接管目录摘要，只从该条目的存储来源读取原 context。来源类型不受支持时返回错误；来源读取失败以 `ImportProblem` 返回并得到空计划。取消或关闭失败时不返回计划。打开失败且上下文已取消时以取消为主；关闭失败时以关闭错误为主，保留同时发生的取消和读取错误。只接受一个候选。
- **提交前重新判定。** `Commit` 在新事务中重新读取目录：刷新要求 ID、目录和磁盘摘要、context、管理信息、来源及全局默认引用关系未变化；普通导入要求决策与新目录重新规划的结果完全一致；否则要求重新预览。
- **刷新预览。** 两种入口共用 `RefreshDiff`，从受管文件和固定候选生成前后值。API 地址仅返回协议、主机和端口，路径变化用 `PathChanged` 表示。先取全局默认锁再取库锁，锁外读取来源并等待确认。合法的外部修改和刷新使用一次事务发布，不先写回摘要。
- **刷新保留身份、清空探测。** 刷新保留 ID、来源和管理信息，用 `model.Entry.ReplaceConfig` 更新摘要并清空 `Probe`；新增条目在提交时生成 ID。
- **交互只限 SSH 建连。** `WithSSHHandoff` 为本次操作提供前台终端交接。OpenSSH 在私有目录建立独立控制连接，连接超时 10 秒，等待认证及就绪最多 90 秒。读取只复用该连接，失效不直连。没有交接能力时走非交互路径。两种模式均由 OpenSSH 按其配置处理主机信任；应用不解析信任提示或读写 `known_hosts`。
- **SSH 读取有界可取消。** 目录和文件读取使用 `BatchMode=yes`，每次限时 15 秒，输出上限 16 MiB。取消时终止读取进程组，错误不含远端内容。打开失败由创建者清理，成功则由调用方在选择和读取结束时调用 `OpenSource.Close`，取消也要释放。带路径分隔符的相对 `exec` 命令没有对应的本地源目录，直接拒绝。
- **SSH 组合故障。** 建连失败后先清理，再恢复前台。恢复失败优先于建连失败，建连失败优先于普通清理失败。清理时若代理停止和控制目录删除均失败，以目录删除失败为主。次因可用 `errors.Is`、`errors.As` 追踪，界面只显示主因对应的安全说明。
- **预览不含正文。** `ImportItem` 只含 context、API 地址、现有 ID、管理信息、动作、原因、同 API 地址标记和依赖；`ImportProblem` 只含来源、context 和错误。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Importer`、`New` | 来源、规划和刷新用例 |
| `ImportSources(ImportSource)` | 返回来源列表；旧 `config-*` 不存在时报错 |
| `Source`、`Open`、`SourceContext` | 打开来源并列出 context；配置正文不交给界面 |
| `ImportDraft`、`NewImportDraft`、`Add` | 收集选中 context 并生成候选 |
| `PlanImport(draft, refresh)` | 返回 `ImportPlan` 和现有管理信息（供表单建议） |
| `PlanRefresh(ctx, id)` | 按稳定 ID 重新读取来源并生成刷新计划 |
| `ImportAction.PlansWrite` | 新增和刷新计划写入，跳过和不变不写入。同批去重、`HasChanges`、CLI 预览强调和全屏预计写入数共用此判断。实际写入以 `Commit` 成功返回的 ID 为准。 |
| `ImportPlan` | `Items`、`HasChanges`、`EditNew`、`Commit` |
| `ImportResult` | CLI 据 ID 数量报告保存数，TUI 据 ID 定位 |
| `ImportAdd`、`ImportSkip`、`ImportRefresh`、`ImportUnchanged` | 动作取值 |
| `ImportNew`、`ImportIdentical`、`ImportSameBatch`、`ImportSameServerInBatch`、`ImportKeepMetadata`、`ImportRequiresRefresh` | 原因取值 |
| `ImportItem`、`ImportProblem` | 结构化预览和无效项 |
| `SourceKind`、`LocalFile`、`LegacyFiles`、`SSHHost` | 来源标识，会持久化到条目来源 |
| `DefaultRemotePath` | SSH 默认远端路径 `/root/.kube/config` |

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增来源类型 | 定义可持久化的 `Source.Kind`/`Locator`/`Path`，复用读取、`kube.Single`、预览和提交；刷新必须能重新打开同一来源 |
| 改刷新匹配 | 保持“按 ID 绑定”并复核摘要、context 和来源；不要改成按名称或地址匹配 |
| 改冲突判定 | 修改 `planImport`，不要在两处复制；同步预览原因和测试 |
| 改 SSH 行为 | 覆盖交互建连、非交互读取、超时、取消、输出上限和错误脱敏；用隔离回环及假 SSH 验证 |
| 新增预览字段 | 放进 `ImportItem`，由 CLI/TUI 各自排版；不要把 CLI 文本塞回用例 |

## 验证

- `decision_test.go` 和 `import_test.go` 覆盖来源优先级、歧义和外改后的去重。`plan_test.go` 分别验证陈旧预览不会改写库、外层事务报错时不返回成功 ID，以及重新提交后返回的 ID 对应实际新增条目。刷新预览、默认入口和提交分别见 `refresh_preview_test.go`、`refresh_default_test.go` 和 `refresh_test.go`。

- `go test ./internal/importing -count=1`
- 覆盖：本地/旧文件/SSH 来源、重复摘要、同批重复、来源变化未刷新、刷新保留 ID 和管理信息并清空探测、预览后目录变化、无效 context、相对引用、SSH 超时与取消
- SSH 测试使用假客户端或本机脚本，不连接真实远端
- 跨入口一致性见 `tests/integration/import_source_test.go`、`tests/integration/ssh_read_test.go` 和 TUI 预览测试。

## 相关文档

- [架构设计：命令归属](../../architecture.md#命令归属)
- [架构设计：扩展路径](../../architecture.md#扩展路径)
- [环境模型](model.md)
- [`internal/kube`](kube.md)
- [`internal/environment`](environment.md)
- [`internal/commands`](commands.md)
