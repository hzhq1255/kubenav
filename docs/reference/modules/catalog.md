# `internal/catalog`

> 核对基准：2026-12-28 / 0.6.0 B2 环境模型与目录

导入来源匹配、去重与刷新决策。只依赖标准库和[环境模型](model.md)，不访问文件、数据库或网络。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 规划导入动作（新增、跳过、刷新、不变）与原因 | 预览排版、确认、退出码或本地化 |
| 用 `ImportKey` 规范来源用于比较 | 解析符号链接、确认实际路径等价性 |

## 边界与不变量

- **导入规划与查询顺序无关。** `PlanImport` 先按 ID 排序已有条目，再按输入顺序给出决策；同批重复摘要归为跳过，同 API 地址只作为预览提示，不参与写入判定。
- 同一 context 优先匹配原始来源 `ExactSource`，没有命中时才考虑等价的旧来源标识。`ImportKey` 忽略重复分隔符、`.` 和绝对路径根部的 `..`，保留其他 `..`。同一匹配键命中多个条目时报错，不按 ID 顺序猜选。目录等价性由来源读取层判断，`catalog` 不访问文件系统。

## 接口

| 接口 | 用途 |
| --- | --- |
| `PlanImport`、`ImportCandidate`、`ImportDecision` | 导入冲突判定；动作与原因由调用方翻译 |
| `ImportAdd`、`ImportSkip`、`ImportRefresh`、`ImportUnchanged` | 动作取值 |
| `ImportNew`、`ImportIdentical`、`ImportSameBatch`、`ImportSameServerInBatch`、`ImportKeepMetadata`、`ImportRequiresRefresh` | 原因取值 |

`ImportDecision` 只带 `ID` 和 `PreviousDigest`，不含凭据或写计划。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 调整导入优先级 | 补 `import_test.go`，覆盖刷新、相同摘要、同批重复和同 API 地址 |

## 验证

- `go test ./internal/catalog -count=1`

## 相关文档

- [导入用例](importconfig.md)
