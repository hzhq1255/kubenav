# V06 人读列表列序复核

[#35](https://github.com/hzhq1255/kubenav/pull/35) 已合并为 `21593ee`。首轮三处旧断言由 `bc644c4` 修正；`32176c8` 修复 25 列状态截断并明确版本和地址来源。原审阅代理确认两条讨论均可解决。[本地全量](https://github.com/hzhq1255/kubenav/pull/35#issuecomment-8027429657)与[主线 CI](https://github.com/hzhq1255/kubenav/actions/runs/51551217687) 均通过。

基线 `5e46e4b`。**通过，P0/P1 为 0。** 范围限于 `ls` 人读布局及其测试、文档。独立复审和全量检查另记在关联 PR。

- `internal/terminal/catalog_list.go:79–120` 读取目录用例已有的命名空间、历史版本和服务地址。沿用 `Item.Availability` 和全局默认标记，不发起探测，不改变筛选或写入。地址通过 `kube.ServerOrigin` 去掉凭据、路径和查询参数。符合[编码规则](../../../docs/coding-rules.md)的外部输入边界。
- `internal/terminal/catalog_list.go:162–268` 按[设计规范](../../../docs/design.md)分配列宽，版本、地址在分组和标签之后。CLI 版本列不加入 TUI 列枚举。`internal/terminal/tui.go:403–444` 自行指定最小宽度，不使用 CLI 的地址宽度。
- `internal/terminal/catalog_list_test.go:19–120` 和 `operations_test.go:83–86` 核对双语、空值、过期历史和不新增请求。`tests/e2e_scenarios.py:1183–1189` 用受控回环服务验证认证失败仍符合服务筛选、版本与地址后置。更新后的 `probe-loopback` 在原二进制失败（`batch-20261224T084303Z-9hrjn0us`），改后通过（`batch-20261224T084806Z-0250n48d`）。
- [兼容契约](../../../docs/architecture.md#兼容契约)：隔离库实测 60、80、112、120 列 PTY，基线与候选的 JSON、YAML、Schema、空筛选、补全、命令与选项元数据、顶层及列表帮助共九项标准流与退出码一致。边界检查通过。未改变持久化格式、插件、选项或退出码。
