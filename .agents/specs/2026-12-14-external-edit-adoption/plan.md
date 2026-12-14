---
type: Work Item Plan
title: "v0.1.1：受管配置外部修改改为静默接管：方案"
---

# v0.1.1：受管配置外部修改改为静默接管：方案

- ID：`2026-12-14-external-edit-adoption`
- 状态：completed

## 核心决策

把摘要不一致从**拒绝条件**改为**接管信号**：

1. 读取条目时先读当前文件，解析并校验单 context 和引用。
2. 结构有效时，重算摘要并只更新目录记录，不重写 YAML。
3. 结构无效时才失败，错误说明真实问题（YAML 无效、context 缺失等），不再出现「外部修改」。
4. 写操作（`ns`）在接管后的文件上改目标字段，覆盖外部写入。
5. 切换前由 CLI 输出一行提示；提示不阻断。

这样既能继续使用 `kubens`，又保留摘要作为后续变化检测。用户明确要求“静默处理、不走我们的就直接覆盖、切换前提示”。

## 数据流

```
命令 → commands 用例
        └─ managed.Reconcile(tx, entry)
             ├─ tx.ReadCurrent(entry)      读当前文件，不校验摘要
             ├─ kube.InspectManaged(...)  必须是合法单 context，context 匹配
             ├─ digest == entry.Digest ? 直接返回
             └─ tx.Apply(Adopt)           只更新 SQLite 摘要
```

`Reconcile` 返回 `(更新后的 entry, details, adopted bool, err)`。`adopted` 只用于切换提示。

## 包改动

| 位置 | 改动 |
| --- | --- |
| `internal/library` | `Transaction.ReadCurrent` 读取当前文件；`Change.Adopt` 允许仅更新摘要，并复核当前文件摘要 |
| `internal/managed` | 新增 `Reconcile`，统一“读取、校验、接管” |
| `internal/commands/activation` | `validatedEntry` 走 Reconcile；`ReadActive` 在来源属于库内条目时接管并认领；`PrepareSwitch` 返回是否接管；`ns` 在事务内接管后写入 |
| `internal/commands/directory` | `describeEntry` 接管后再生成详情；摘要不一致不再产生 `ConfigProblem` |
| `internal/commands/probe` | 探测前接管；保存历史仍复核摘要 |
| `internal/commands/activation/remove.go` | 预览与提交使用接管后的条目 |
| `internal/commands/transfer` | 备份前在同一事务内接管全部条目 |
| `internal/commands/importconfig` | 预览/刷新前接管 |
| `internal/terminal` | `use`/`-e` 切换前调用 `PrepareSwitch`，接管时输出中性提示 |
| `internal/terminal/locale*` | 新增提示文案；移除/保留旧错误文案 |

## `library` 细节

`Change.Adopt`：

- 不能与 `Delete` 或 `Data` 同时使用。
- 事务内读取当前文件，计算摘要必须等于 `Entry.Digest`，否则报错要求重试（防止接管期间又被改写）。
- 只写 SQLite 目录记录，不产生文件事务清单；提交是原子的。
- `stage` 对 Adopt 跳过硬链接/旧文件暂存，避免现有 `readConfig` 的摘要校验。

`ReadCurrent`：

- 复用路径、权限和大小检查，但不比较摘要。
- 不暴露给终端层；只交给 `managed.Reconcile`。

## 冲突与并发

- 接管后、写入前文件再次变化：`tx.Read` 或写入校验会失败，返回“配置在操作期间发生变化，请重试”，不覆盖未知内容。
- 两个 KubeNav 进程并发接管：都在库锁内执行；后一个看到摘要已一致，不再写。
- 外部进程正在写文件：解析失败的概率上升，此时按真实配置错误处理，不接管半截文件。

## 提示语义

`PrepareSwitch(id)` 在全局锁和库事务内接管条目，返回 `adopted`。终端在真正切换前输出：

- 中文：`配置已更新，切换将使用当前文件。`
- 英文：`Config changed; switching will use the current file.`

不使用「外部修改」「配置无效」等措辞，不要求确认。

## 兼容与版本

- 不改变命令、选项、退出码、机器协议、SQLite schema 或备份 v1。
- 行为变化：以前拒绝的操作现在成功；这是修复，按 `0.x` 规则作为 `0.1.1` 发布。
- `CHANGELOG.md` 增加 `[0.1.1]` 的「修复」条目。
- 更新 `docs/reference/cli/{use,ns,probe}.md`、`docs/guides/switch-scope.md`、`skills/kubenav/SKILL.md` 与 `docs/architecture.md` 的已知差距。
- 已发布标签不移动；发布前需要单独的发布授权。

## 测试

- `library`：Adopt 只更新摘要；摘要不匹配时拒绝；与 Delete/Data 组合被拒绝。
- `managed`：有效外部修改被接管；损坏 YAML、context 不匹配不接管。
- `activation`：`use`、`-e`、`current`、`ns`、`rm` 在外部修改后继续工作；`ns` 覆盖外部 namespace。
- `directory`/`probe`/`transfer`：`ls`、`show`、`probe`、`backup` 不再因摘要失败。
- `terminal`：切换前提示只在接管时出现，`--prompt`/`--get-*` 不受影响。
- 真实 zsh 双会话、E2E 场景和全量 `go test -race ./...`。
- 用隔离 HOME 复现 `kubens` 写入，逐项验证验收清单。

## 风险

- 接管会丢失“文件曾被外部修改”的历史信号；这是需求明确接受的取舍。
- `backup` 前接管全部条目会增加一次全库读取；库通常很小，可接受。
- 若文件在解析与接管之间被改写，Adopt 的摘要复核会失败并要求重试，不会写入错误摘要。

关联：[Issue](issue.md)、[Task](task.md)。
