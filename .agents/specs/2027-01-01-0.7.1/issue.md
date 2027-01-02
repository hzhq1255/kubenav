# 0.7.1 本地验收

v0.7.0 复现：合成库默认 bravo，目录首项 alpha，左栏选中导入后 `u` 使 `current --prompt` 首行变为 alpha。`d` 进入删除检查。另见 #52 的 `shell sample/alpha -n sample/b` 错补目标。60/80/120 列观察到空勾选框、重复搜索词，`ls` 另附三行说明。

- [x] P01 `TestSidebarDoesNotDispatchCatalogActions` 在修复前报「侧栏误触目录操作 u」。修复后五个条目键不启动任务或弹窗，默认保持 beta，返回目录可切到 alpha。
- [x] P02 `tests/shell.zsh` 新增用例在原插件退出 1，修复后通过。覆盖长短参数、等号、值后目标及 `run --` 子命令边界。未引入命名空间候选。
- [x] P03 `TestRefreshDefaultNamespaceSetting` 对照写入与清除，`TestCatalogListAtTerminalWidths` 排除中英文括注。合成库人读为 `default`，`effective.namespaceImplicit` 仍为 true。
- [x] P04 `TestTargetMatchingHelp`、`TestChineseCLIWorkflowLeavesScriptDataUntranslated` 和 `probe-loopback` 覆盖参数下沉、图例和探测时效。中文管道帮助从 82 行缩至 34 行。
- [x] P05 `TestShowTerminalSections` 覆盖中英文 60/80/120 列与禁色；`TestSelectorVisualBaseline` 核对 60/80/120/275 列；`TestSwitchDuringRepeatedResize` 检查 16/24 行搜索词换位；`tui-shared` 覆盖隐藏勾选、批量编辑和取消。

## 第二轮本机验收

- [x] U01、U02：`TestCatalogAndPickerSearch` 对照多词、大小写、中文、标签、隐藏 ID、命名空间和无匹配；`TestVisibleMatches` 检查重叠命中、组合字符、截断和人工编号。
- [x] U03–U05：`TestSharedCatalogColumnsAndSummary` 核对宽屏列序、默认命名空间和 API 来源；`TestCatalogDisplayNamesStableAndUnique` 等覆盖同名、编号碰撞和缩放。`TestItemAvailability` 和 `ls` 测试保留历史状态与整体可用性差异。
- [x] U06、U07：`TestSidebarDoesNotDispatchCatalogActions` 复核焦点与默认值。选择器和目录直接读取具名摘要，详情保留用户引用，地址不带路径。
- [x] U08–U10：`TestShortCatalogPadding`、`TestAuroraDirectory`、`TestAuroraWideFrame` 验证短列表、高屏、缩放和摘要；`TestSelectorVisualBaseline` 对照 60、80、120、275 列。核对实际模拟屏：前两档仅第 3 行变化，宽屏另调整第 7–10 行列序和字段。图例移入帮助，写入确认仍在原流程。
- [x] U11：Go 1.26.12，首次 quality-z__26j0c 在新增测试格式检查停止，格式化后 `COVERAGE_BASE=v0.7.0 make verify` 通过。见 `results/quality-g3pcpbqe/report.md`，E2E `batch-20270101T022601Z-cb0k7yds`。需求 10/10、验收 13/13、E2E 15/15，Race 通过。综合 93.98%（较同机 v0.7.0 增加 0.07 个百分点），变更块 99.24%（第一轮 100%）。基准采样 20 项，未作性能比较。

隔离 HOME 中用正式版建立四条合成记录，包括中文重名和默认命名空间。正式版与本地候选读取同一库，第一轮 26 组输出加 10 个查询的 JSON/YAML、命名空间与标签筛选共 48 组逐字节一致。该对照不覆盖所有写入或退出码。未跑安全扫描、远端 CI 或 Skill L3/L4。

## 第一轮本机验证 · 2027-01-01

工作区基于 49c9b54，macOS arm64，Go 1.26.12。首次 `make verify` 在格式检查发现翻译表对齐差异（quality-p59dmsvg），用项目工具链格式化。第二次 quality-rgbztjt1 的 `probe-loopback` 仍从列表查找 24 小时说明；改为检查帮助并断言列表无页脚，单项 batch-20261231T181624Z-svxy7mgt 通过。

最终 `COVERAGE_BASE=v0.7.0 make verify`：`results/quality-qnv2qro5/report.md`，E2E `batch-20261231T181929Z-etzz356y`。检查、单测、Race、覆盖率与基准测试通过，验收 13/13，E2E 15/15。综合覆盖率与同机 v0.7.0（quality-4emh_73f）均为 93.91%，变更块 100%。基准只采样，未作性能对比。

另用正式版在临时 HOME 导入未指定命名空间的单条配置并切换，候选与正式版分别读取同一库：命令列表、16 个命令的选项元数据、`__complete`、`current --prompt`、`path` 及 `current`、`ls`、`show` 的 JSON/YAML 共 26 组逐字节相同。未覆盖远端 CI、安全扫描及分发安装。见[自审记录](review.md)。
