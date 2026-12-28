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

## 交接测试清单

`v0.5.2` 和 B1 的 `internal` 测试源码均有 354 个 `Test` 函数和 1 个 `Benchmark`，名称逐项对照无缺失。对照 `bce6e13` 时必须另外保留正式补丁的 `TestNamespaceRejectsChangedDigestOnReread` 和 `TestWriteRequiresCompletePreview` 的短写子用例。以下旧快照新增用例在对应批次迁入，不能用同名测试数量替代行为核对。

| 批次 | 原快照中的用例 | 验收行为 |
| --- | --- | --- |
| B4 | `TestImportResultRequiresSuccessfulTransaction` | 写入失败不返回成功 ID；核对既有 `TestImportFocusWithHiddenAPIPath` 的定位断言 |
| B5 | `TestProbeDiagnosticUsesErrorIdentity` | 诊断按错误身份分类 |
| C1 | `TestSelectorVisualBaseline` | 保留 60、80、120、275 列的禁色文本基线，视觉材料跟随渲染模块 |
| C1 | `TestPickerFitsShortColumnsAndLongTags` | 核对短列、长标签、焦点和列对齐 |
