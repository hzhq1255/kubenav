# `internal/protocol`

> 核对基准：2026-12-30 / 0.6.2 输出与诊断

## 职责

把业务结果转换为四个查询命令的机器输出，统一编码和离线 Schema。[commands](commands.md) 注册选项、识别离线请求、绑定标准流并处理退出码。[cli/output](cli-output.md) 把已投影的数据和检查短写的输出流交给 `Write`。离线 Schema 单独写出。

## 接口与边界

| 输入 | 输出规则 |
| --- | --- |
| [ls](../cli/ls.md)、[show](../cli/show.md) | `Entries` 从 `environment.Item` 逐字段构建 `Entry`。`ls` 返回数组，`show` 返回单个元素。空标签和依赖写为 `[]`，探测时间用 UTC RFC3339Nano，从未探测为空串。仅非空 ID 与默认 ID 相同时标记全局默认。 |
| [current](../cli/current.md) | `ProjectCurrent` 投影生效引用和配置路径。受管条目与全局默认分别映射，缺失时保留 `null`。 |
| [probe](../cli/probe.md) | `ProjectProbe` 接收名称、ID 和 `kube.Result`，用稳定枚举表示服务与认证状态，`success` 取决于 `probe.FailureReason`。缺失 ID、未收到的 HTTP 状态为 `null`，无尝试时输出空数组。 |

`Write` 输出两空格缩进、关闭 HTML 转义的 JSON，或等价的 YAML。编码或写入错误返回调用方。`WriteSchema` 从实际输出类型生成 Draft 2020-12，将可空字段的说明提升到属性上。导出别名保留原类型名，避免改变 `$defs` 和 `$ref`。

## 常见改动

新增字段时明确来源、单位、空值、枚举和字段说明，核对对应命令契约。不要直接序列化领域模型。命令行 `--schema` 的参数识别见[离线 Schema](../cli/help.md#离线-schema)。

## 验证

`go test ./internal/protocol ./internal/commands -run 'Schema|Machine|Output|Probe|GlobalDefault' -count=1`。使用旧版和候选二进制在相同临时库中对照四份 Schema、JSON/YAML、标准错误和退出码。
