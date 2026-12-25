# `internal/commands/activation`

> 核对基准：2026-12-25 / 工作区生效配置与默认入口

[源码](../../../../internal/commands/activation) · [模块索引](../../README.md) · [`use`](use.md) · [`current`](current.md) · [`shell`](shell.md) · [`run`](run.md) · [`rm`](rm.md) · [`ns`](ns.md)

生效环境、全局/会话切换、安全删除和命名空间切换。`use`、`current`、`rm` 和 `ns` 共用这里的环境读取、引用保护和写入锁。

## 职责

- [`effective.go`](../../../../internal/commands/activation/effective.go) 加载实际生效配置，认领受管条目。加载期间入口改指其他文件时返回 `ErrSourceChanged`；`current` 仍可展示可读但未认领的配置。
- [`default.go`](../../../../internal/commands/activation/default.go) 管理全局入口、软链替换、引用判断和默认锁。[`switch.go`](../../../../internal/commands/activation/switch.go) 复核切换目标并协调切换。会话副本由 [`session.go`](../../../../internal/commands/activation/session.go) 管理。

| 负责 | 不负责 |
| --- | --- |
| 读取调用进程实际生效的配置并识别所属受管条目 | 解析 CLI 参数、选择条目或渲染界面 |
| 校验并切换全局默认软链 | 直接读写 SQLite；只通过 `library.Transaction` |
| 绑定会话、生成独立配置、复核作用域 | 修改父 shell 环境变量 |
| 删除前检查全局默认和当前会话引用，并在锁内复核 | 枚举其他终端无法检查的引用 |
| 读取命名空间候选、在线列表失败时回退，并改写受管条目命名空间 | 执行外部认证程序或验证命名空间是否真实存在 |

## 边界与不变量

- 删除预览由 `PlanRemoval` 统一去掉 API 路径。交互式 `ns` 在普通终端生成候选前按目标摘要读取原件，用 `MatchesManaged` 核对实际加载的配置；会话副本从同一份内容生成配置和目标摘要。

- **锁顺序固定。** 需要同时持有全局默认锁和库锁时，先取全局默认锁（`~/.kswitch-default.guard`），再在 `library.InTransaction` 内复核和写入。全局锁保护软链切换；库锁同时完成事务恢复。
- **刷新按目录项判断默认引用。** `DefaultReferences` 区分指向同一受管目录项的别名和独立硬链接。替换文件后，独立硬链接仍保留旧内容。无法判断时不提交。
- **不持锁等待用户或网络。** 确认、选择器和集群列表读取在锁外进行；`Switch` 只在已取得目标和候选后进入锁内复核，命名空间列表在库事务外请求。
- **认领需要完整匹配。** 加载前后核对生效来源指向的受管 ID。只有引用都属于同一条目，且通过 `managed.Reconcile` 校验、context 与实际生效 context 一致时才认领。`Current` 无法认领时仍展示实际生效详情。供探测使用的 `ReadActive` 区分库外来源与认领失败：前者不写历史，后者返回错误。独立副本不认领来源条目。
- **写前接管。** 读取受管来源时经 `managed.Reconcile` 接受结构有效的外部修改；`PrepareSwitch` 给全局切换返回 `adopted`。
- **全局默认只改软链。** 目标已存在且不是软链时拒绝覆盖；新链接先在同目录创建临时链接，再 `rename` 到目标；已指向同一路径时只做持久化。切换成功后同步 `.kube` 和 HOME 目录项。
- **删除提交复核。** `PlanRemoval` 生成 `RemovalPreview`（条目、路径、API 地址、当前会话引用）；`Commit` 重新加锁，要求条目名称和摘要未变化、仍未成为全局默认，然后先同步默认入口再删除条目和凭据文件。
- **会话切换不改全局默认。** `NewRuntime` 绑定进程标记和配置入口。`Open` 创建副本或原地切换；`Attach` 登记进程，`Close` 回收。新建时 `SessionCopy` 携带锁内取得的条目名称和副本实际写入的命名空间，供终端提示，不扩展存储格式。复制时相对证书、密钥、令牌文件和相对可执行路径以受管文件目录为基准。
- **命名空间写入遵循作用域。** `Switch` 在会话内只改副本；普通终端只改当前生效受管条目的 namespace。`Current` 同时返回实际来源和全局默认，终端层不再分次查询拼接。
- **取消优先。** `CandidatesContext` 在调用方取消或超时时返回 `ctx.Err()`，不用离线候选掩盖取消；只有列表请求自身失败且上下文仍有效时才回退。
- **错误不带凭据。** 只返回固定分类和可操作原因；不返回 kubeconfig 正文、token 或下游原始响应。
- **视图数据在终端层。** `Current` 和 `RemovalPreview` 是稳定数据；`currentDetailFields`、删除预览的字段顺序和文案由 `internal/terminal` 生成，本包不返回 `detailField` 或 TUI 文档。

## 接口

### 环境与切换

| 接口 | 用途 |
| --- | --- |
| `Environment`、`New` | 环境读取、全局/会话切换、删除规划 |
| `Current(env)`、`Current` 值 | 实际生效详情、配置来源顺序、context/cluster/user 来源和可认领条目 |
| `Effective(env)` | 仅查询实际生效环境，提示符和 getter 无需全局默认关联 |
| `ReadActive(ctx, env)` | 同时返回 `kube.Active` 和可认领条目；探测等待锁时取消，不发布接管变更 |
| `DefaultID()` | 全局默认指向的受管 ID；无法识别时为空 |
| `SwitchTarget`、`ViewedTarget(id, name, digest)` | 直接指定只传 ID；交互选择绑定展示时的名称和摘要 |
| `PrepareSwitch(target)`、`SwitchDefault(target)`、`Open(scope, target, namespace)` | 全局预检查不代替写入复核。更新默认软链、创建或替换副本时都在事务内重验目标 |
| `OverridesDefault(env, target, relative)` | 判断显式入口与全局默认是否不同。目录内相对引用允许同一目录的不同别名；越出目录时，入口目录路径不同仍提示覆盖。不额外读取凭据 |
| `ErrEntryMissing` | 准备或提交切换时目标已删除，调用方可用 `errors.Is` 识别并提示重新选择 |
| `PlanRemoval(id, env)`、`RemovalPlan`、`RemovalPreview` | 预览并提交删除；`Preview` 返回结构化数据，`Commit` 重新复核 |

### 命名空间

| 接口 | 用途 |
| --- | --- |
| `Namespace`、`NewNamespace` | 与 `New` 共用同一受管库和默认入口 |
| `Candidates`、`CandidatesContext` | 在线候选；失败时回退本地候选并给出固定原因 |
| `LocalCandidates` | 不访问集群的本地候选 |
| `NamespaceCandidates` | `Names`、`Current`、`Online`、回退 `Reason` 和目标快照 `Target` |
| `SwitchSelected(env, namespace, target)` | 与异步刷新共用菜单目标；锁内核对来源 ID 和内容摘要再写入 |
| `Switch(env, namespace)` | 校验并写入当前受管 context 的 namespace；返回 `NamespaceChange` |

`RemovalPreview` 是删除预览的稳定数据形状；CLI 与 TUI 各自排版，不解析 CLI 文本。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 调整认领条件 | 同步 `ReadActive`、`Current` 和 `activeEntry`；保持“实际生效”与“库内条目”可区分 |
| 新增写入路径 | 沿用“先全局锁、后库锁、锁内复核”的顺序；预览与提交分开 |
| 改删除判定 | 补全局默认、当前会话引用、检查失败和提交前变化四类用例；`RemovalPreview` 不新增凭据 |
| 改命名空间来源 | 在线列表仍走 `kube.ListNamespaces`；回退原因只使用固定分类 |
| 支持其他 shell | 只新增适配器，不复制切换、引用检查或写入用例 |

## 验证

- `go test ./internal/commands/activation -count=1`
- 涉及并发、锁顺序或取消时补 `go test -race ./internal/commands/activation`
- 覆盖：全局默认被引用时拒绝删除、提交前条目变化、非软链默认入口、会话路径分隔符、库外配置、context 不匹配、在线列表失败回退和取消
- 用临时 HOME、临时库和回环 API；不接真实集群、真实 `~/.kube/config` 或已安装插件

## 相关文档

- [架构设计：切换与状态](../../../architecture.md#切换与状态)
- [架构设计：用例与界面](../../../architecture.md#用例与界面)
- [架构设计：命令归属](../../../architecture.md#命令归属)
- [`internal/managed`](../../managed/README.md)
- [`internal/library`](../../library/README.md)
- [`internal/kube`](../../kube/README.md)
