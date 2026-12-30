# `internal/commands`

> 核对基准：2026-12-30 / 0.6.2 输出与诊断

## 职责

CLI/TUI 的组装层：解析入口、注册命令、调用用例、本地化、机器输出和终端呈现。业务判定与写入不在这里实现，两种界面都调用同一批用例。

终端为 [CLI 选择器](cli-selector.md)组装控制台与候选来源，`selector.Picker` 判断是否回退到编号菜单。布局改动需核对[四档视觉基线](cli-selector/visual/selector.md)。

根包仅导出 `Execute`。`root.go` 创建命令树。`newRoot` 按 `rootOptions` 中各命令的依赖注册全部 16 个公开子命令。`find` 按完整名称查找可见命令。各子包对应的命令契约见[索引](../README.md)。

`dispatcher.execute` 将裸调用转给 `use`，执行前检查完整命令名。未知命令和选项解析错误返回 `cli.ErrSyntax`，子命令帮助使用 `writeCommandHelp`。

`commands/zsh` 处理插件内部的[环境操作和条目补全](../cli/help.md#机器协议)。`dispatcher` 在构造命令树前将 `__kn_env` 后的参数传给快捷入口，在构造命令树后调用 `__complete` 回调。两者均不出现在公开命令列表中。

`skipLanguage` 按原始参数判断是否跳过语言偏好：`path`、单独的 `__complete`、`current` 加一个受支持的 Shell 字段。`__complete` 带尾随参数时仍执行补全，但会先加载偏好。

`commands/import` 的 Go 包名为 `importcmd`。导入和刷新共用该命令，来源、初始元数据、上下文名称和全选标记分别传给 `Collector.Collect`。`Menu.Source` 处理来源选择，仅本地文件使用路径编辑器。`Menu.ChooseContexts` 显示来源的上下文并解析编号。命令参数结构留在子包内。

`commands/probe` 使用 `probe.Observation` 探测当前配置或受管目标。机器模式先写已取得的结果，再按目标顺序合并公开诊断。结果写入失败时直接返回写入错误。人读结果由命令使用 [CLI 共用排版](cli-view.md) 绘制。

`commands/use` 提供裸命令与显式切换共用的名称和执行流程。命令根包组装 `Backend`，`commands/tui` 检查交互条件并启动[全屏界面](tui.md)。

`commands/ns` 分别调用直接切换和带目标复核的切换接口，成功后将实际变更交给终端，并返回结果输出错误。

`commands/shell` 允许交互选取目标，`commands/run` 要求精确匹配。两者共用根包注入的启动函数，原样返回进程状态和错误。

## 注册与执行

注册时不读取目录、不访问终端。全局帮助、Schema 和补全元数据可用空业务依赖构造命令树。终端组装时绑定标准流。

`exitCode` 先按 [errs.Primary](errs.md) 判定状态。成功返回 0；`process.Status` 直接返回子进程退出码，不追加诊断；`interaction.ErrCancelled` 向 stderr 写中性提示并返回 2；其他错误返回 1。普通错误即使文本为 `cancelled` 也返回 1。由 [interaction](interaction.md) 选择安全诊断并逐条翻译，CLI 为每条加 `kubenav:` 前缀。stderr 失败时停止报告，保留主状态。

`writeRootHelp` 按使用场景分组，`writeCommandHelp` 展示单个命令的用法和可见选项。两者与 zsh 快捷帮助共用[帮助行排版](cli-view.md)。全局和子命令帮助写入失败时返回 `helpWriteError`，`exitCode` 保留退出码 `0`。`writeMetadata` 只接收完整的 `__command_metadata commands` 或 `__command_metadata flags COMMAND` 请求。输出顺序、未知命令和机器字段见[帮助与补全](../cli/help.md)。

`newRoot` 为 `ls`、`show`、`current` 和 `probe` 注册 `--schema`。`offlineSchema` 用各命令的选项集区分独立请求、选项值和 `--` 后的字面目标。独立请求由 [protocol.WriteSchema](protocol.md) 根据登记的实际输出类型生成，参数冲突返回 `cli.ErrSyntax`。详见[离线 Schema](../cli/help.md#离线-schema)。

SSH 导入和刷新由[控制台](cli-console.md#ssh-交接)检查终端输入、输出和前台进程组，仅在满足交互条件时交出控制终端。命令根包为[全屏界面](tui.md)组装前台检查回调，`commands/tui` 传入终端属性恢复回调，`tui` 在事件循环中暂停和恢复屏幕。连接生命周期由 [importing](importing.md) 管理。

[CLI 控制台](cli-console.md)和 TUI 的本地导入路径输入共用 [completion.LocalPathCompleter()](completion.md)。控制台只在前台交互终端临时切换输入模式，退出字段时恢复；TUI 使用现有输入弹窗。两者仍通过导入用例读取已提交的路径。

| 负责 | 不负责 |
| --- | --- |
| 调用 `settings` 解析路径，按 `skipLanguage` 加载偏好，通过 `wiring` 取得用例 | 打开数据库、读写受管 YAML 或取得业务锁 |
| 组装命令依赖、绑定标准流并传递执行结果 | 判定导入冲突、摘要接管或删除引用 |
| 注入交互菜单、表单和确认回调 | 解析 kubeconfig、探测集群或生成备份归档 |
| 全屏依赖、选择器组装与命令回调绑定 | 作为公开 Go SDK 或让界面各自实现写入 |
| 人读本地化和机器协议写出 | 决定持久化格式、退出条件或业务状态 |

## 边界与不变量

专用协议沿用 `v0.6.1` 的写入约定。`__command_metadata` 和 `__complete` 在写入失败时仍继续枚举，单独的输出故障不改变退出码。`__kn_env select` 写出路径和 `--schema` 写出 JSON 时，底层显式写错返回 `1`，无错误短写仍返回 `0`。调用方需校验数据完整性。回归见 `TestDedicatedProtocolWriteFailures`。

- `cli.go` 在读取设置和创建库之前调用 `offlineSchema`。已处理的请求直接返回；字面参数继续走正常命令路径。

### 共享用例

- `__kn_env` 复用 `Scope`、条目选择器和 `PrepareSwitch`；不调用 `SwitchDefault`。只有 zsh 快捷入口负责导出或清除父 Shell 的变量。见[机器协议](../cli/help.md#机器协议)。

- `bindApp` 将 [wiring.New](wiring.md) 返回的能力绑定到 `app`，环境切换和命名空间操作共用同一运行时。
- `app.tuiOptions()` 给全屏界面传入目录、激活、导入、修复、探测、备份恢复能力和语言、作用域信息。全屏只查询会话作用域，只探测受管条目。SSH 交接前通过回调检查输入、输出与前台进程组。`terminalUI` 不持有完整 `app`、CLI 控制台或命令注册表。
- CLI 和 TUI 调用同一用例方法；界面只决定输入方式、字段顺序、预览排版和结果呈现。TUI 不构造 CLI 参数，也不截取 CLI 输出作为业务判断依据。
- 导入/刷新、删除和恢复直接消费 `ImportItem`、`ImportProblem`、`RemovalPreview`、`RestorePreview`；CLI 预览和 `tui/preview.go` 各自排版。编辑、切换、`current` 和探测在 TUI 中也使用结构化字段或文档。
- 确认和提交是两步：预览数据来自用例，确认由 `console` 或 TUI 对话框完成，提交仍由用例在锁内复核。界面不缓存提交结果，也不因重绘或尺寸变化触发写操作。
- CLI 的导入、修复、删除、编辑和恢复用 [cli/output](cli-output.md) 记录首次写入错误，包括短写。预览写入失败时，必须在读取确认前返回错误。

### 机器协议

- `cobra.go` 为[探测命令](../cli/probe.md)组装目录、探测用例、选择器、语言和输出流。命令排版人读结果，`exitCode` 将公开诊断逐行写入错误流。
- CLI 和 TUI 通过 [interaction](interaction.md) 调用 `probe.Batch`。`NewProbeRow` 通过 `errors.Is` 识别 `activation.ErrSourceChanged` 和 `probe.ErrConfigChanged`，只翻译固定诊断，不展示包装详情或按同名文本匹配。

- `__command_metadata commands|flags` 在读取路径和打开库之前返回；命令和选项来自 Cobra 注册，逐行输出、保持顺序，不初始化配置库。
- `__complete` 输出成对的 ID 和名称，每项两行；允许尾随参数，但只有不带参数时才跳过语言偏好加载。`current --prompt` 固定三行：显示名称（可认领时为条目名称，否则为 context）、context、namespace；省略命名空间时按 Kubernetes 规则输出 `default`。
- `current --get-config-name`、`--get-context`、`--get-user`、`--get-cluster`、`--get-namespace` 各输出一行；用户为空时为空行，缺省 namespace 输出 `default`。`skipLanguage` 按 `current.IsShellField` 识别原始单参数请求，跳过语言偏好加载。裸 `path` 在路径初始化前调用 `path.WriteEffective`。
- **`ls -o json|yaml` 投影。** `protocol.Entries` 生成数组；空库和零匹配都写成 `[]`，不混入人读提示。输出格式由 [cli/output](cli-output.md) 解析。对象字段顺序不构成契约。
- 机器模式跳过列表、宽度、颜色、折行和本地化组件。行式协议的字段顺序、换行、空行和转义属于兼容契约。
- **进程适配。** `shell`、`run` 在取得副本后启动进程、等待退出并清理，子进程标准流原样透传。新建交互式 `shell` 仅在 `Start` 和 `Attach` 成功后向 stderr 输出副本信息，`Wait` 后提示返回，清理失败另报。`path` 仅输出路径。`show` 与 `ls` 共享条目模型，`current` 单独报告作用域。
- 退出码由 `exitCode` 统一映射：成功 `0`、错误 `1`、显式取消 `2`。错误和取消写 stderr；取消是中性结果，不写成成功。

### 输出流与能力

- `ls` 人读列表只取一次当前时间，向 `environment.Item.Availability` 查询各条目的可用性；不复用 `Item.Status()` 作为可用性，也不改变全屏目录、筛选或机器字段。

- 普通结果、详情和帮助写 stdout；交互菜单、预览/确认、警告、错误和取消写 stderr。`console` 的输入读取与提示输出分离，允许重定向输入继续使用编号菜单和确认。
- 只要 `NO_COLOR` 存在（包括空值）、`TERM=dumb` 或目标流不是 TTY，就不发 SGR、清屏或光标控制。`TERM=dumb` 的行式回退使用 `-` 和 `...` 等 ASCII 装饰，不改写用户数据。
- 人读宽度按目标 writer 的内宽计算，TUI 按全屏和组件内宽计算；断点为 `<72`、`72–111`、`≥112`。字素宽度、截断和折行使用 `uniseg`，不按字节或 rune 数估算。
- `display` 在写出前把控制字符和格式字符替换为 `�`；TUI 额外转义 tview 标签。净化发生在排版前，样式不改变可见宽度。
- 非 TTY 输入仍可完成编号选择与 `[y/N]` 确认；空确认表示取消，EOF 不循环等待。全屏选择器要求 stdin 和 stderr 都是 TTY 且 `TERM != dumb`，否则退回行式菜单。
- **全屏选择器交互。** `↑`/`↓`、`PgUp`/`PgDn` 移动或翻页，列表模式下 `Home`/`End` 跳首尾；直接输入或 `/` 开始搜索，`Ctrl-U` 或退格清空并返回列表；`?` 开关帮助，`Tab` 打开可滚动的完整详情、再按 `Tab` 返回；`Esc`/`Ctrl-C` 取消，只有列表模式下有可见候选时 `Enter` 才确认。窗口小于 36 列或 12 行时只显示放大提示并只接受取消，恢复尺寸后按稳定 ID 保留筛选和焦点。重名或截断后显示相同的候选在名称后补初始候选位置的 `#序号`，碰撞检测会继续追加直到可区分；配置问题只显示「配置无效」，不展示历史探测状态。
- **行式回退安全。** 编号菜单写 stderr，只能选择当前搜索结果显示的编号；初始候选的完整 ID 绕过菜单过滤仍可用。终端输入时允许就地纠正无效选择，重定向输入遇到无效选择直接报错；留空或 `q` 取消。
- `tui` 要求 stdin 和 stdout 都是交互终端且 `TERM != dumb`；否则向 stderr 给出 `kubenav ls` / `kubenav --help` 提示并返回错误。全屏小于 36 列 × 12 行时显示放大提示，保留取消/退出，不执行隐藏的写操作。
- CLI 的全屏选择器在未注入 `screen` 时使用控制终端（`/dev/tty`），不占用用于返回会话路径的 stdout；测试可以传入模拟屏幕。

### 结构化界面数据

- [view.UI](cli-view.md) 排版 `interaction.DetailField` 的标签、值和 `presentation.Role`；业务状态来自用例字段，界面只映射颜色和强调。
- `interaction.EntryDetails` 把 `environment.Item` 组织为条目、Kubernetes 引用、来源/配置和历史探测分组；`interaction.CurrentDetailFields` 把 `activation.Current` 组织为作用域、实际引用和配置来源。CLI 的 `show`/`current` 与 TUI 的快速/完整详情共用这些字段。
- `cobraRoot` 为 [ls](../cli/ls.md) 注入目录、默认条目查询、输出流和语言。列表和空库提示由命令包绘制。
- `cobra.go` 为 `dispatcher` 注入命令树、环境操作和补全回调。`bindings.go` 通过 `interaction.SwitchNotice` 提供覆盖提示文本。[use](../cli/use.md) 排版外改提示、切换结果和覆盖提示。
- `bindings.go` 的 `picker` 组装环境和命名空间选择器。`cobra.go` 为 [ns](../cli/ns.md) 注入 `Picker.Namespace`，返回所选名称和对应的 `NamespaceTarget`。命令负责排版切换结果。
- `bindings.go` 的 `chooseShellTarget` 限制菜单预读。`launcher` 为 `commands/shell` 和 `commands/run` 组装[子进程适配器](cli-process.md)，`exitCode` 将 `process.Status` 转换为退出码。
- `cobra.go` 将 `tuiOptions()` 绑定到 [commands/tui](../cli/tui.md) 的 `Options.Start`。
- 导入与刷新成功后按 `ImportResult.IDs` 定位，不再根据名称、来源或脱敏后的 API 地址推断条目。
- 焦点 `>`、全局默认 `*`、导入来源当前 context 的 `*` 和勾选 `[x]` 是不同标记；TUI 重绘、筛选和尺寸变化按稳定 ID 保留有效焦点。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Execute(args, in, out, stderr) int` | 进程入口；将执行结果交给 `exitCode` |
| `run`、`executeCobra` | 调用 [settings.ResolvePaths](settings.md) 取得目录，按入口加载语言和组装活动库，处理帮助旁路，调用命令分派器 |
| `bindApp`、`app` | 按能力绑定用例；CLI 与 TUI 共用 |
| `console.Console` | 从 `cli/console` 注入提问与确认能力；终端组装缓冲输入、stderr 和语言，按 shell 与 SSH 交接需要限制预读 |
| `view.New`、`output.Operation.CheckPreview` | CLI 字段、角色、折行、裁剪、颜色和预览完整性检查 |
| `interaction.EntryDetails`、`interaction.CurrentDetailFields` | 条目与当前配置详情字段模型 |
| `output.WithTable.Parse`、`protocol.Entries` | `ls` 的 `table`/`json`/`yaml` 格式解析与机器投影 |
| `importMenu`、`cobraRoot` | 为[导入命令](../cli/import.md)的 `Collector` 组装菜单、原始输入和导入用例。后续确认仍读取原控制台 |
| `cobraRoot` 中的修复组装 | 提供修复用例、语言、输出流和确认函数；[修复命令](../cli/repair.md) 检查预览完整性并输出提交结果 |
| `cobraRoot` 中的表单与确认组装 | [编辑](../cli/edit.md)和[导入](../cli/import.md)复用[控制台](cli-console.md)的 `MetadataForm`。两者与[删除](../cli/rm.md)共用 `Confirm`，各命令自行排版预览和结果 |
| `cobraRoot` 中的备份与恢复组装 | 提供用例、语言和输出流；[恢复命令](../cli/restore.md) 完成预览写入检查后调用 `Console.Confirm` |
| `app.tuiOptions`、`app.picker` | 全屏依赖与内联选择器组装 |
| `run`、`executeCobra` | 读取设置前调用 `writeMetadata`，按语言调用全局或子命令帮助；`__complete` 调用 `zsh.Complete` |
| `run`、`skipLanguage` | 按原始参数判断是否跳过偏好；需要时调用 [settings.LoadLanguage](settings.md) |
| [render](render.md) | 人读文本的字格、折行和裁剪，调用方提供列预算和省略符 |

## 常见改动

命令声明和执行入口放入对应子包的 `command.go`。命令专属逻辑与测试可按[命令目录规范](../../coding-rules.md#命令目录)分文件。多条命令复用的参数能力见 [cli](cli.md)。子命令只接收执行所需的接口和回调，避免传入整个应用实例。

| 改动 | 约束 |
| --- | --- |
| 新增子命令 | 通过 `newRoot` 注册，在 `cobraRoot` 组装依赖，加入帮助分组，补参数语法和退出码说明；机器元数据从同一注册生成 |
| 新增显示字段 | 先让用例提供结构化数据，再加入 `EntryDetails`/`CurrentDetailFields` 或 TUI 文档；不要从 CLI 字符串反解析 |
| 新增预览/确认 | 用例返回值类型，CLI 与 TUI 分别排版；保持默认取消、阻断原因和提交只执行一次 |
| 调整样式或断点 | 改 `cli/view/ui.go`、列表或 TUI 主题；覆盖 60/80/120、CJK、空列、`NO_COLOR` 和非 TTY，机器输出保持不变 |
| 调整机器协议 | 单独冻结写出分支，补字节比对和真实 zsh 验证；人读快照不能替代协议测试 |
| 新增选择器输入 | 保持 TTY 全屏与行式菜单的同一候选语义；过滤基于原值，不用截断后的文本；目标碰撞用稳定 `#序号`，编号回退只能选当前显示项 |

## 验证

`go test ./internal/commands/... ./tests/integration -count=1`。注册变更还需对照旧版帮助、标志元数据、补全、诊断与退出码。

- `root_test.go`、`startup_test.go`、`dispatch_test.go` 和 `schema_test.go` 验证命令树、启动、分派及离线请求。需要注入私有回调、检查原始错误或验证终端绑定的用例留在根包。
- `cancellation_test.go` 直接核对取消错误身份；`bindings_test.go`、`picker_test.go`、`namespace_menu_test.go` 和 `process_test.go` 验证切换提示、选择器与进程绑定。`ui_test.go` 对照根帮助和多条命令的终端排版。
- 单命令参数及输出在对应子包验证。跨命令工作流见 `tests/integration`，临时库和终端夹具分别见 `testdata/commandtest` 和 `testdata/clitest`。
- 涉及并发、取消或 TUI 后台任务时补 `go test -race ./internal/commands/... ./tests/integration ./internal/tui`。
- 人工或 PTY 检查 60/80/120 列、CJK/组合字符、彩色与 `NO_COLOR`（含空值）、`TERM=dumb`、管道/文件、仅一条流为 TTY；确认机器输出无 ANSI
- 真实 zsh 的快捷命令、补全和隔离作用域用 `zsh -f tests/shell.zsh <二进制>`；跨版本输出对照使用已发布二进制。

## 相关文档

- [终端界面设计规范](../../design.md)
- [架构设计：用例与界面](../../architecture.md#用例与界面)
- [架构设计：兼容契约](../../architecture.md#兼容契约)
- [架构设计：可选的 shell 集成](../../architecture.md#可选的-shell-集成)
- [`internal/environment`](environment.md)
- [`internal/importing`](importing.md)
- [`internal/activation`](activation.md)
