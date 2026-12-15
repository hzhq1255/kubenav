# `internal/commands/activation`

> 核对基准：2026-12-15 / v0.2.0-dev 工作区

生效环境、全局/会话切换、安全删除和命名空间切换。`use`、`current`、`rm` 和 `ns` 共用这里的环境读取、引用保护和写入锁。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 读取调用进程实际生效的配置并识别所属受管条目 | 解析 CLI 参数、选择条目或渲染界面 |
| 校验并切换全局默认软链 | 直接读写 SQLite；只通过 `library.Transaction` |
| 校验会话路径并返回给 zsh 包装函数 | 修改父 shell 环境变量 |
| 删除前检查全局默认和当前会话引用，并在锁内复核 | 枚举其他终端无法检查的引用 |
| 读取命名空间候选、在线列表失败时回退，并改写受管条目命名空间 | 执行外部认证程序或验证命名空间是否真实存在 |

## 边界与不变量

- **锁顺序固定。** 需要同时持有全局默认锁和库锁时，先取全局默认锁（`~/.kswitch-default.guard`），再在 `library.InTransaction` 内复核和写入。全局锁保护软链切换；库锁同时完成事务恢复。
- **不持锁等待用户或网络。** 确认、选择器和集群列表读取在锁外进行；`Switch` 只在已取得目标和候选后进入锁内复核，命名空间列表在库事务外请求。
- **认领需要完整匹配。** `ReadActive` 读取合并后的配置；只有所有引用来源都指向同一受管 ID，且条目通过 `managed.Reconcile` 校验、context 与实际生效 context 一致时，才在 `Current.Managed` 中认领。不能认领时仍返回实际生效详情。
- **写前接管。** `SwitchDefault`、`ShellPath`、`PlanRemoval`、`PrepareSwitch` 和 `Switch` 都先经 `managed.Reconcile` 接受结构有效的外部修改；`PrepareSwitch` 单独返回 `adopted` 供界面提示。
- **全局默认只改软链。** 目标已存在且不是软链时拒绝覆盖；新链接先在同目录创建临时链接，再 `rename` 到目标；已指向同一路径时只做持久化。切换成功后同步 `.kube` 和 HOME 目录项。
- **删除提交复核。** `PlanRemoval` 生成 `RemovalPreview`（条目、路径、API 地址、当前会话引用）；`Commit` 重新加锁，要求条目名称和摘要未变化、仍未成为全局默认，然后先同步默认入口再删除条目和凭据文件。
- **会话切换不改全局默认。** `ShellPath` 只校验并返回 `configs/<id>.yaml` 路径；路径含 `KUBECONFIG` 列表分隔符时拒绝。
- **命名空间写入是共享的。** `Switch` 只改当前生效受管条目当前 context 的 namespace，保留 ID、管理信息和探测历史；生效配置不是受管条目时拒绝写入，不尝试降级为库外修改。
- **取消优先。** `CandidatesContext` 在调用方取消或超时时返回 `ctx.Err()`，不用离线候选掩盖取消；只有列表请求自身失败且上下文仍有效时才回退。
- **错误不带凭据。** 只返回固定分类和可操作原因；不返回 kubeconfig 正文、token 或下游原始响应。
- **视图数据在终端层。** `Current` 和 `RemovalPreview` 是稳定数据；`currentDetailFields`、删除预览的字段顺序和文案由 `internal/terminal` 生成，本包不返回 `detailField` 或 TUI 文档。

## 接口

### 环境与切换

| 接口 | 用途 |
| --- | --- |
| `Environment`、`New` | 环境读取、全局/会话切换、删除规划 |
| `Current(env)`、`Current` 值 | 实际生效详情、配置来源顺序、context/cluster/user 来源和可认领条目 |
| `ReadActive(env)` | 同时返回 `kube.Active` 和可认领条目；供探测复用 |
| `DefaultID()` | 全局默认指向的受管 ID；无法识别时为空 |
| `PrepareSwitch(id)`、`ShellPath(id)`、`SwitchDefault(id)` | 接管并提示、取会话路径、切换全局默认 |
| `PlanRemoval(id, env)`、`RemovalPlan`、`RemovalPreview` | 预览并提交删除；`Preview` 返回结构化数据，`Commit` 重新复核 |

### 命名空间

| 接口 | 用途 |
| --- | --- |
| `Namespace`、`NewNamespace` | 与 `New` 共用同一受管库和默认入口 |
| `Candidates`、`CandidatesContext` | 在线候选；失败时回退本地候选并给出固定原因 |
| `LocalCandidates` | 不访问集群的本地候选 |
| `NamespaceCandidates` | `Names`、`Current`、`Online` 和回退 `Reason` |
| `Switch(env, namespace)` | 校验并写入当前受管 context 的 namespace；返回 `NamespaceChange` |

`RemovalPreview` 是删除预览的稳定数据形状；CLI 与 TUI 各自排版，不解析 CLI 文本。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 调整认领条件 | 同步 `ReadActive`、`Current` 和 `unmanagedReason`；保持“实际生效”与“库内条目”可区分 |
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

- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [架构设计：用例与界面](../../architecture.md#用例与界面)
- [架构设计：命令归属](../../architecture.md#命令归属)
- [`internal/managed`](managed.md)
- [`internal/library`](library.md)
- [`internal/kube`](kube.md)
