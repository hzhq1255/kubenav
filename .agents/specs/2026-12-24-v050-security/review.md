# 0.5.0 构建依赖安全升级评审

基线 `c9d38df`，核对 [兼容契约](../../../docs/architecture.md#兼容契约)、[编码规则](../../../docs/coding-rules.md)和[测试门禁](../../../docs/release.md#测试门禁)。

**复核通过。** [#33 的 P1](https://github.com/hzhq1255/kubenav/pull/33#discussion_r5043525142) 指出 Go 1.27.0–1.27.4 满足编译下限，但仍受 GO-2026-7049、7051、7052 影响。安装说明和更新日志已区分编译下限与 1.27.5 修复线。隔离安装显式指定 Go 1.26.12，已用 `go version` 核实产物。[原审阅代理确认](https://github.com/hzhq1255/kubenav/pull/33#discussion_r5043564349) `6983346` 可解决，[CI 核实](https://github.com/hzhq1255/kubenav/pull/33#issuecomment-8025402076)安全告警从 32 条降至 0，合并为 `bf9fea2`。

- `go.mod:3` 将最低工具链从 1.26.0 提至 1.26.12。CI 和标签工作流都从该文件读取版本；升级前的编译器不能在禁用自动工具链切换时构建新源码。README、测试指南和安装说明已同步。
- `go.mod:12–13,42–44`：`x/net v0.64.0` 要求 `x/text v0.44.0`、`x/sys v0.50.0`、`x/term v0.48.0`。`go.sum` 同步依赖图，包括 `x/sync`；不更换 SQLite 驱动、不改变独立 SSH 测试模块。没有新增业务调用、命令、协议、库格式或写入路径。
- `tests/security.py:81–97` 对旧基线已有命中只告警。旧主线批次 `quality-ci-51523487757-2` 有 32 条历史公告。新候选须核对扫描器实际工具链和告警清单，不能仅凭作业成功断言风险消除。未修改扫描规则、基线或例外。
- 本地 `go mod verify`、`go mod tidy -diff`、依赖方向、文档和 Skill 结构检查通过。固定扫描器未安装在本地，安全扫描以 CI 为准。完整验证和复核结果记录在关联 PR。
