# `internal/interaction`

> 核对基准：2027-01-01 / 0.7.1 目录、摘要与详情

`CurrentSections`、`EntrySections` 分别与当前环境和条目详情的字段组同序。`DetailRole` 标记只读详情中的关键值，保留原有状态和风险提示。具体颜色、键帽和分隔线由各界面绘制。

`CurrentHeading` 和 `CurrentDetailFields` 从同一份 `activation.Current` 读取环境及作用域。标题供普通交互终端和 TUI 使用，分组详情保留 ID、来源和历史。副本和全局来自同一条目时也分别标出入口。

## 职责

CLI 和全屏界面通过同一组函数把业务数据转成详情、预览和诊断。需要选择或编辑时，调用方传入交互回调。这里不读取标准流、不绘制屏幕、不处理命令参数或机器输出。

`PublicError` 优先保留 [errs](errs.md) 的外层公开说明；否则按领域错误身份选择诊断，未知原因只显示调用方的固定提示。`DiagnosticText` 翻译模板与明确标记的原因键，名称和目标 ID 原样填入。`ErrorText` 按顺序拼接各行。调用方负责最终的控制字符处理和界面转义。

## 接口与边界

| 场景 | 接口与约束 |
| --- | --- |
| 导入 | `ReadImportSource` 询问来源，`CollectImport` 依次打开来源并收集上下文，关闭已打开的来源。`EditImport` 把用户编辑交回计划。匹配、去重、复核和提交归 [importing](importing.md)。 |
| 编辑与修复 | `Suggestions`、`MetadataChanges` 提供候选和差异；`EditImport` 只为新增项计算 `ImportProgress`。`RefreshPreview` 与 `RefreshChangesFirst` 共用刷新字段，后者将 API 地址提前。`RepairFields` 组织修复预览，诊断保留可识别的错误或固定安全文案。 |
| 删除 | `RemovalReferences` 仅在 [activation](activation.md) 允许删除时生成默认状态、副本提示、引用路径和其他终端警告。引用检查错误只决定标签，不显示原始错误。CLI 逐条排版路径，全屏按字段和提示分组。 |
| 目录与当前环境 | `EntryDetails`、`CurrentDetailFields` 返回按组排列的 `DetailField`，由两端分别排版。`SwitchNotice` 只用 `Entries`、`ConfigPath` 查询目录，通过激活接口判断环境变量是否仍覆盖默认配置。 |
| 字段与摘要 | `CatalogListColumns` 定义共用列名与宽度预算，列编号给出展示顺序。`CatalogFields`、`CatalogValue` 提供目录值，状态由入口明确选择 `CatalogAvailability` 或历史服务状态。`TargetSummary` 通过具名连接字段提供摘要，只展示 API 来源，不临时加载文件或从详情分组下标取值。 |
| 探测 | `probe_batch.go` 中的 `CollectProbes` 调用 [probe.Batch](probe.md)，保留完成顺序和取消错误。`probe_display.go` 中的 `NewProbeRow` 按错误身份选择固定诊断，保留已收到的响应；`ProbeReviewText` 按终端能力显示尝试顺序和缺失的 HTTP 状态。 |
| 取消 | `ErrCancelled` 标记交互取消。`SSHContext` 监听终止信号，终端交接与恢复由各界面执行。 |
| 探测状态 | `ProbeStatuses` 按菜单顺序返回独立的筛选候选。`CanonicalProbeStatus` 用完整译文解析中文输入，兼容旧称「服务可用」，未知值原样保留。`ProbeStatusText` 在探测表中显示短标签「意外 HTTP 状态」，筛选器仍使用「服务返回意外 HTTP 状态」。 |

## 常见改动

共用字段保留原始值和角色，使用方在输出时处理控制字符、标签转义和折行。通用呈现见 [presentation](presentation.md)，本地路径补全见 [ui/completion](completion.md)。命令专属格式留在对应入口。

## 验证

`go test -race ./internal/interaction ./internal/commands/... ./internal/tui -run 'Import|Refresh|Repair|Removal|Probe|Switch|Current|TUI' -count=1`。同时核对两端的预览内容、取消后没有写入、错误不泄露路径和凭据。
