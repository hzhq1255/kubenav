# 0.4.5 架构评审

2026-12-23，基线 `v0.4.4`（`8a19566`）至本地工作区。范围为[八项冻结需求](issue.md)，不包含之前未提交的 0.5.0 设计。架构结论：通过，P0/P1 未关闭项为 0。发布仍须核实候选提交的 CI 安全门禁。

补充复核：按维护者决定，`make verify` 不依赖本地扫描器。`make tools` 仅向项目 `.tools/bin` 安装指定版本；`make tools-check` 只读核对构建信息。CI 使用同一版本清单，扫描器缺失、失败或缺证据仍阻断。`python3 -B -m unittest discover -s tests -v` 13 项通过，含模拟安装与 CI 缺项回归。缺工具时 `make tools-check` 退出 2，未创建安装目录。此前本地阻断批次保留，不改写历史结论。

## PR #17 增量复核

独立审阅 `8dcd2e2` 时发现两项 P1。`tests/report.py` 现将未跟踪文件的类型和权限纳入来源摘要；临时 Git 仓库中，同名同内容的普通文件、可执行文件、软链产生三个不同摘要。`tests/security.py` 的版本探测限定本机工具链、关闭工作区和代理；用要求 Go 1.99.0 的临时 `go.work` 禁网复现了原下载尝试，修复后成功读取本机 Go 构建信息。显式安装不受影响。`python3 -B -m unittest discover -s tests` 13 项通过。

## 边界与兼容性

- 对照[用例和兼容契约](../../../docs/architecture.md)，`managed.Find` 用哨兵保留原错误信息，`activation` 向终端转交；TUI 只处理重新选择提示，不复制切换或事务。`kube.ParseManaged` 按原 client-go 文件引用列表分类，`activation` 仅核对入口目录身份，不额外加载凭据。父目录引用保守提醒，未提前实施 0.5.0 的来源路径解析。
- 对照[界面规范](../../../docs/design.md)，CLI/TUI 共享覆盖提示，表单只改变页脚可见性。帮助按命令补充双语说明，不改匹配、`path` 初始化边界、补全、机器协议、插件命令、数据库或备份格式。未增加依赖。帮助、接管指南、测试入口与质量 Skill 同步；用户 Skill 原有匹配及安全规则继续适用。
- 按[测试规范](../../../docs/testing.md)复核 `tests/quality.py` 到 `tests/report.py`：分项证据独占写入，按批次、提交和工作区摘要匹配。报告复用 E2E 清单和结果，不调用测试，不收录原始凭据或日志。CI 仅增加只读 Ubuntu 汇总作业，不调整标签构建流程。

## 已处理的发现与证据

独立审阅发现四项 P1：`tests/quality.py:54` 子测试跳过可能被父级通过覆盖；`tests/report.py:55` 验收行缺空格被忽略；`tests/report.py:94` 缺安全子项仍可能通过；`.github/workflows/ci.yml:212` 重建时丢失上游失败状态。已改为子项失败或跳过优先、逐格校验验收清单、核对四项扫描结果、归档并复查 CI 作业结论。`python3 -B -m unittest discover -s tests -p test_report.py -v` 四项通过。

修前回归复现删除目标、快捷命令、编辑页脚和目录别名问题。修后定向 Go、真实 zsh 及 `tui-shared` 批次 `batch-20261223T031037Z-14f3p0sl` 通过。临时 HOME 实跑接管指南，恢复前后普通文件 `cmp` 一致。

首批 `quality-smoke045`：`make check`、`make test`、`make race`、`COVERAGE_BASE=v0.4.4 make coverage`、`make benchmark` 退出 0，E2E `batch-20261223T031539Z-i9i1_gmy` 13/13，综合 90.43%、变更块 96%。zsh 并发插桩出现元数据写入错误，可能漏计，已增加报告告警。无同条件性能与覆盖率基线，不能判断回退。`make security` 和 `make report` 均退出 2：模块校验通过，三个扫描器缺失，不视为安全通过。修订报告逻辑后须另建批次验证；远端 CI 及正式发布未执行。
