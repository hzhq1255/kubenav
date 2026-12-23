# 0.4.5 质量工程收尾与交互修复

2026-12-23，基于 `v0.4.4`。承接[质量工程候选](../2026-12-21-quality-engineering/issue.md)、[独立评审 P2](../2026-12-22-ssh-import/review.md)及[帮助与指南](../2026-12-22-ssh-import/issue.md)。三项选择器 P3 不计入验收。

冻结需求：QE08 QE09 R01 R02 R03 R04 F06 F07

验收 ID 前缀为需求 ID。证据列只引用测试，不复制测试正文。标记 `-` 表示尚未关联；多项证据须全部通过。E2E ID 对应 [唯一用例清单](../../../tests/e2e-cases.jsonl)。

| 验收 ID | 验收条件 | 证据 |
| --- | --- | --- |
| QE08-AC01 | 冻结需求逐项可追踪，未关联、跳过和未执行均不能计为通过 | py:test_report.ReportTests.test_trace |
| QE09-AC01 | 同批证据生成两种报告，区分阻断和告警，不重跑测试 | py:test_report.ReportTests.test_report |
| QE09-AC02 | 拒绝混用其他工作区或批次的证据；扫描缺项和 CI 失败在重建时仍阻断 | py:test_report.ReportTests.test_provenance py:test_report.ReportTests.test_scans_and_ci_replay |
| QE09-AC03 | 本地扫描器按需安装，版本检查不写入；本地未扫描明确标记，CI 缺扫描仍阻断 | py:test_quality.QualityTests.test_scanner_tools py:test_report.ReportTests.test_report py:test_report.ReportTests.test_scans_and_ci_replay |
| R01-AC01 | 准备或提交前删除目标，提示重新选择且不改变入口或副本 | go:terminal.TestReselectMissingTarget e2e:tui-shared |
| R02-AC01 | 覆盖提示不假定用户快捷键名，仍指明如何清除覆盖 | go:terminal.TestShortcutNotice |
| R03-AC01 | 编辑时不显示目录快捷键，退出表单后恢复 | go:terminal.TestEditFooter |
| R04-AC01 | 等效目录别名不误报，相对引用实际可能不同仍警告 | go:terminal.TestDirectoryAliasNotice go:terminal.TestSwitchNoticeAliasReferenceBase |
| F06-AC01 | 中英文帮助区分模糊选择与精确匹配，不放宽自动化目标选择 | go:terminal.TestTargetMatchingHelp |
| F07-AC01 | 普通入口可保留、导入、切换、验证及恢复 | go:terminal.TestFirstAdoptionGuide e2e:cli-lifecycle |
