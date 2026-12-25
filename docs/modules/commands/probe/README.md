# `internal/commands/probe`

> 核对基准：2026-12-25 / 工作区探测错误分类

[源码](../../../../internal/commands/probe) · [模块索引](../../README.md) · [`probe`](probe.md)

探测编排、取消边界和探测历史保存。`probe` 命令和 TUI 的单项/批量探测共用这里的读取与保存逻辑。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 探测当前实际生效配置，能认领时保存历史 | 渲染结果表、颜色或退出码 |
| 按 ID 读取、接管并探测受管条目 | 定义服务/身份分类（属于 `internal/kube`） |
| 保存服务状态、版本、时间和整体结论 | 保存身份分类或 API 尝试链 |
| 在保存前复核条目 ID 和摘要 | 决定批量部分失败如何退出 |
| 遵守调用方 `context.Context` 的取消和超时 | 执行外部认证程序、改写 kubeconfig |

## 边界与不变量

- 保存前发现条目摘要变化，或有效配置与受管内容不匹配时返回 `ErrConfigChanged`，保留已完成的探测响应。终端按错误身份选择固定诊断，不展示包装错误中的路径或正文。

- **探测不持库锁等待网络。** `ProbeEntry` 先在事务内读取并关闭会话，再发起网络请求；保存时重新进入事务。
- **历史区分服务和整体结论。** 保存 `catalog.Probe{Time, Status, Version, Outcome}`；身份分类和 `ReviewAttempts` 只进入返回值，不写入目录。
- **结果绑定原配置。** 保存前重新按 ID 读取；分别复核目录摘要和磁盘实际摘要，任一不符则拒绝保存，不把旧凭据结果写到刷新后的条目。
- **取消不写历史。** 请求前、读取后和保存前都检查 `ctx.Err()`；取消直接返回，不生成探测记录。一旦进入 `tx.Apply`，事务结果优先，迟到的取消不改变已提交结果。
- **库外配置也可探测。** `ProbeCurrent` 探测实际生效配置；只有 `ReadActive` 能认领受管条目时才保存历史，库外结果只返回。
- **条目读取先接管。** `ProbeEntry` 用 `managed.Find` + `managed.Reconcile`，结构有效的外部修改会先更新摘要，再探测磁盘当前内容。
- **判定共用。** `FailureReason` 优先返回服务失败原因；服务可用时仅明确身份失败导致整体失败。CLI、TUI 和历史保存共用此判定。终端负责翻译和批量汇总。结果行、重名区分和字段顺序也在终端层生成。
- **不运行认证程序。** 依赖 `exec` 或 `auth-provider` 的配置返回 `external authentication required`，不发起请求。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Observation`、`New(store, activeReader)` | 探测当前配置或指定条目 |
| `ProbeCurrent(ctx, env, timeout)` | 探测实际生效配置，返回 `ProbeResult`；可认领时保存 |
| `ProbeEntry(ctx, id, timeout)` | 按 ID 读取、接管并探测一个受管条目 |
| `ProbeResult` | `ID`、`Name` 和 `kube.Result`；库外结果 `ID` 为空 |
| `store`、`activeReader`（包内接口） | 只依赖事务与生效配置读取所需能力 |

`activeReader` 由 `activation.Environment` 满足，但本包不 import `activation`；探测复用生效配置读取，不复制切换规则。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增结果字段 | 区分持久化字段和仅展示字段；身份、尝试链和接口错误不入库 |
| 改保存条件 | 保持 ID 与摘要复核、取消检查和“发布后以事务为准”的边界 |
| 改批量行为 | 批量循环留在终端层；本包保持单项、可取消，不自行重试 |
| 改超时语义 | 沿用 `kube.Probe` 的网络超时；调用方取消仍应立即返回 |
| 新增探测类型 | 明确定义为服务可用性还是附注，避免把附注写进 `Probe.Status` |

## 验证

- `go test ./internal/commands/probe -count=1`
- 涉及取消、并发保存或锁时补 `go test -race ./internal/commands/probe`
- 覆盖：探测期间配置被改写、取消发生在请求前/请求中/保存前、库外配置、依赖外部认证、条目消失
- 使用回环 API 和临时库；不接真实集群

## 相关文档

- [架构设计：切换与状态](../../../architecture.md#切换与状态)
- [架构设计：用例与界面](../../../architecture.md#用例与界面)
- [`internal/kube`](../../kube/README.md)
- [`internal/managed`](../../managed/README.md)
- [`internal/activation`](../activation/README.md)
