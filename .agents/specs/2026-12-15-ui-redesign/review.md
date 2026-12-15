# v0.2.0 终端 UI 重设计 架构评审

- 评审范围：工作区（`2026-12-15-ui-redesign`，基于 `main@563b492`）
- 评审时间：2026-12-15
- 结论：有条件通过（P0/P1 为 0，P2/P3 记录后处理）

## 变更概览

| 项 | 内容 |
| --- | --- |
| 涉及包 | `terminal` 为主，`commands/directory`、`kube` 仅补充人读字段 |
| 受影响入口 | 全部 CLI 子命令、选择器、预览/确认/结果、全屏 TUI |
| 新增文件 | `ui.go`、`catalog_list.go`、`tui_style.go`、`tui_actions.go`、设计文档、spec |
| 依赖或格式变化 | 无新依赖；无 SQLite schema、库布局、备份 v1 或机器协议变化 |

## 结论摘要

| 级别 | 数量 | 是否阻断 |
| --- | --- | --- |
| P0 | 0 | 否 |
| P1 | 0 | 否 |
| P2 | 2 | 否 |
| P3 | 1 | 否 |

建议提交。UI 渲染集中在 terminal 层，用例、锁、事务和持久化边界未变化。

## 发现

### P2 旧 CLI 文本适配仍保留

- 位置：`internal/terminal/catalog.go` 的 `writeDetails`、`probe.go` 的 `writeProbeTable`、`import.go` 的 `writeImportPreview`、`console.go` 的 `tuiAdapter`
- 事实：TUI 已改用 `tuiDocument`、`detailField` 和结构化预览，不再调用这些旧适配；它们仍被测试或死分支引用。
- 影响：两套人读渲染路径并存，后续修改容易漏掉一侧，形成文档/行为漂移。
- 修复方向：后续删除旧适配、`metadataFunc` 和对应的旧表格测试；机器协议测试保留。当前不影响运行时行为。

### P2 选择器在大量条目时偏纵向

- 位置：`internal/terminal/catalog.go` 的 `chooseWithTitle`
- 事实：每个候选项以标题 + 字段续行展示；少量条目清晰，大量条目时需要滚动。
- 影响：可读性优于旧卡片，但密度低于设计规范中的“列表”目标。
- 修复方向：条目数超过阈值时改为紧凑单行列表，详情放选中项摘要；当前测试覆盖 60/80/120，未出现溢出。

### P3 非 TTY 宽度约定分散

- 位置：`ui.go` 的 `widthOrDefault`（80）与 `catalog_list.go` 的 `catalogListDefault`（120）
- 事实：不同视图对未知宽度有不同默认值，均已写进契约页。
- 影响：无运行时错误；维护者需要记住两个默认值。
- 修复方向：如后续统一，抽到共享常量并补布局测试。

## 已核对且通过

- 依赖方向：`check_boundaries.py` 通过（13 个包）；UI 数据模型只在 terminal 内，业务包未依赖 tview/uniseg。
- 职责归属：`ui.go`/`tui_style.go` 只做字格、角色、字段和文档渲染；用例、锁、事务、机器协议仍在原边界。
- 机器协议：`machine_bytes_test.go` 对 `__complete`、`__command_metadata`、`current` 6 种模式、`-e` 两种包装、失败/取消做字节对照；26 项旧版对照一致。
- 响应式：`ui_test.go`、`catalog_list_test.go`、`selector_test.go`、`tui_test.go` 覆盖 60/80/120、CJK/组合字符、空列、`NO_COLOR`、`TERM=dumb`、非 TTY、12 行矮屏。
- 交互：TUI 快照和按键流程覆盖导入、刷新、编辑、切换、备份/恢复、删除、单项/批量探测、帮助、确认、取消和 resize 保持选中。
- 验证证据：`gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./...`、`zsh -f tests/shell.zsh`、`python3 tests/e2e.py --binary <new> --baseline <v0.1.1>` 10/10 通过；`check_docs.py` 34 个文档通过。

## 未验证与假设

- 未在真实 macOS/Linux CI 之外的其他终端模拟器逐像素检查；使用 tcell 模拟屏和 tmux。
- 未连接真实内部集群或 SSH；探测/SSH 使用回环和模拟依赖。
- TUI 的旧适配删除（P2）留待后续，当前不影响行为。

## 提交建议

- 可提交；P2/P3 记录为后续清理项。
