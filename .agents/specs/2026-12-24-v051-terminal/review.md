# 0.5.1 终端显示修复架构评审

2026-12-24 · `v0.5.0` 到工作区（含未跟踪测试）· 通过，P0/P1 为 0。

## 范围与依据

按 [架构设计](../../../docs/architecture.md) 的包职责和兼容契约、[编码规则](../../../docs/coding-rules.md) 的变更完整性、[终端设计](../../../docs/design.md) 的颜色及布局、[测试规范](../../../docs/testing.md) 的跨版本验证核对。

- `internal/terminal/catalog_list.go` 复用 `Item.Availability` 计算时效、摘要与异常。核对 `internal/commands/probe/probe.go:25-33`：服务可用且整体失败对应认证失败。历史呈现只读取已存状态，不发网络请求，不回写结论。中英文复用同一判断和样式角色。
- `internal/terminal/tui.go:276` 以完整目录顺序消除截断碰撞，渲染名称仅用于展示。筛选继续按服务状态，焦点和勾选仍按 ID，未增加写入入口。批量确认与锁内复核路径不变。
- 变更止于终端适配层，未增加依赖、存储格式、备份字段或机器协议。核对 `ls`、TUI 契约、索引、设计、README、Skill 和更新日志。`tests/e2e_scenarios.py` 对回环 401 保留精确的结果断言。
- 首轮发现的过期认证失败误显、TUI 状态语义变化和英文端口截断已复验关闭。宽屏密度复验见[验收记录](task.md)。

本次评审覆盖本地工作区。远端平台矩阵、安全扫描、PR 复审与正式发布产物不在本次验收范围。

## 2026-12-25 PR #38 补充评审

[独立代理审阅](https://github.com/hzhq1255/kubenav/pull/38#pullrequestreview-6503005888)指出两处 P2：`tui.go:297` 的组内序号可能随碰撞切换为目录序号，`catalog_list.go:95` 的同排预算受列宽上限约束。保留已验收的显示逻辑，修正设计与契约，补充 30→14→30 格名称和 120 列长分组回归。`go test ./internal/terminal -run 'TestCatalog(DisplayNames|List)' -count=1` 通过。无生产代码、数据或协议变化，P0/P1 为零。原审阅人复核见 PR 讨论。
