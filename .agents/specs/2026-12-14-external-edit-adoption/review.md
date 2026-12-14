# v0.1.1 外部修改接管 架构评审

- 评审范围：工作区（`2026-12-14-external-edit-adoption`）
- 评审时间：2026-12-14
- 结论：有条件通过（P0/P1 为 0，P2 两项记录后处理）

## 变更概览

| 项 | 内容 |
| --- | --- |
| 涉及包 | `library`、`managed`、`commands/activation`、`commands/directory`、`commands/probe`、`commands/transfer`、`commands/importconfig`、`terminal` |
| 受影响入口 | CLI 的 `use`/`ns`/`probe`/`backup`/`rm`/`import`，TUI 读取路径；不改变 zsh 协议 |
| 新增文件 | 规格记录、`library`/`managed`/各命令包测试 |
| 依赖或格式变化 | `managed` 新增对 `library` 的依赖；无 SQLite schema、库布局或备份格式变化 |

## 结论摘要

| 级别 | 数量 | 是否阻断 |
| --- | --- | --- |
| P0 | 0 | 否 |
| P1 | 0 | 否 |
| P2 | 1 | 否 |
| P3 | 1 | 否 |

建议提交。摘要接管只更新目录记录，不重写 YAML；写入仍走 `library` 事务。

## 发现

### P2 预览路径会更新摘要

- 位置：`internal/commands/importconfig/import.go:279`、`internal/commands/activation/remove.go:46`
- 事实：`PlanImport`、`PlanRemoval` 在预览阶段调用 `Reconcile`，若摘要不一致会立即更新目录记录。
- 影响：用户只查看预览或取消操作时，目录摘要已改变；配置正文不变，用户可观察行为不受影响。
- 修复方向：如需严格只读预览，预览改用 `managed.InspectCurrent`，在 Commit/切换提交前再接管。当前接受这一取舍，因为接管本身就是需求要求的静默行为。

### P3 同一路径重复读取

- 位置：`internal/commands/activation/namespace.go:201`、`internal/commands/probe/probe.go:69`
- 事实：`Reconcile` 读取一次当前文件，随后 `tx.Read` 再读一次以取正文。
- 影响：仅多一次本地小文件读取；两次读取之间若文件变化会明确失败，不会写入旧内容。
- 修复方向：可让 `Reconcile` 同时返回原始字节，减少一次读取；当前不构成风险。

## 已核对且通过

- 依赖方向：`check_boundaries.py` 通过（13 个包）；`managed → library` 为向下依赖，无循环；命令包之间仍无互相 import。
- 职责归属：接管规则集中在 `managed`，库事务和文件布局仍由 `library` 独占；`managed` 只更新目录摘要，不重写 YAML。
- 写入与锁：`Change.Adopt` 在库事务内复核当前文件摘要后只写 SQLite；`ns` 的 namespace 写入仍走 `library` 事务并重新计算摘要；全局锁先于库锁。
- 兼容性：未改命令、退出码、机器协议、SQLite schema、库布局或备份 v1；外部修改从拒绝改为接管，已在 `CHANGELOG.md` 和契约文档记录。
- 入口完整性：`use`、`-e`（经选择器）、`ns`、`current`、`probe`、`ls`/`show`、`backup`、`rm`、`import --refresh` 均已接入或验证。CLI 与 TUI 的 `switchDefault` 共用 `PrepareSwitch` 提示路径；TUI 提示进入操作结果对话框。
- 验证证据：`go vet ./...`、`go test ./...`、`go test -race ./...`、真实 zsh 测试、10 项 tmux E2E（`results/batch-20261214T092853Z-ri7_glsa`）通过；隔离环境实测 `kubens` 修改后 `ls` 正常、`use` 提示并成功、`ns` 覆盖为 team-b、`backup`/`restore`/`refresh`/`rm` 成功。

## 未验证与假设

- 未运行 Linux 本机测试；由 CI 覆盖。
- 未验证外部进程与 KubeNav 同时写同一文件的强一致；当前在事务内复核摘要并要求重试。
- TUI 提示显示在操作结果对话框中，属于切换操作完成后的可见反馈；未做切换前确认。

## 提交建议

- 可提交；P2/P3 记录后可另行处理。
