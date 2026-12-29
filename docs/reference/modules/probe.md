# `internal/probe`

> 核对基准：2026-12-29 / 0.6.0 探测取消与外改接管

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

- **探测不持库锁等待网络。** `ProbeEntry` 先在事务内读取并关闭会话，再发起网络请求；保存时重新进入事务。
- **历史区分服务和整体结论。** 保存 `model.Probe{Time, Status, Version, Outcome}`；身份分类和 `ReviewAttempts` 只进入返回值，不写入目录。
- **结果绑定原配置。** 保存前重新按 ID 读取；分别复核目录摘要和磁盘实际摘要，任一不符则拒绝保存，不把旧凭据结果写到刷新后的条目。
- **取消不写历史。** 请求前、读取后和保存前都检查 `ctx.Err()`；取消直接返回，不生成探测记录。一旦进入 `tx.Apply`，事务结果优先，迟到的取消不改变已提交结果。
- **库外配置也可探测。** `ProbeCurrent` 探测实际生效配置；只有 `ReadActive` 能认领受管条目时才保存历史，库外结果只返回。
- **条目读取先接管。** `ProbeEntry` 用 `environment.Find` 定位条目，再调用 `environment.ReconcileContext` 并传入探测上下文。发现有效的外部修改时，写入摘要前会检查取消状态；此时已取消则不接管，进入 `Apply` 后以事务结果为准。接管成功后再探测磁盘当前内容。
- **判定共用。** `FailureReason` 优先返回服务失败原因；服务可用时仅明确身份失败导致整体失败。CLI、TUI 和历史保存共用此判定。终端负责翻译和批量汇总。结果行、重名区分和字段顺序也在终端层生成。
- **不运行认证程序。** 依赖 `exec` 或 `auth-provider` 的配置返回 `external authentication required`，不发起请求。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Observation`、`New(store, activeReader)` | 探测当前配置或指定条目 |
| `Batch(ctx, reader, targets, timeout)` | 只要求 `EntryProber.ProbeEntry`，按输入顺序返回 `BatchItem`，每项包含 `ProbeResult` 和单项错误 |
| `ErrConfigChanged` | 目录摘要变化或生效配置与受管文件不匹配时拒绝保存，保留已取得的响应 |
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
| 改批量行为 | `Batch` 遇单项失败或单项网络超时继续执行，不自行重试。调用方取消或到达截止时间时不启动下一项；请求中止不追加空响应，保存中止保留响应与错误。即使最后一项中止也返回批次错误。终端只转换展示和退出状态 |
| 改超时语义 | 沿用 `kube.Probe` 的网络超时；调用方取消仍应立即返回 |
| 新增探测类型 | 明确定义为服务可用性还是附注，避免把附注写进 `Probe.Status` |

## 验证

- `go test ./internal/probe -count=1`
- 涉及取消、并发保存或锁时补 `go test -race ./internal/probe`
- 覆盖：探测期间配置被改写、取消发生在请求前/请求中/保存前、库外配置、依赖外部认证、条目消失
- 使用回环 API 和临时库；不接真实集群

## 相关文档

- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [架构设计：用例与界面](../../architecture.md#用例与界面)
- [`internal/kube`](kube.md)
- [`internal/environment`](environment.md)
- [`internal/activation`](activation.md)
