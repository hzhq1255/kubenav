# KubeNav 架构设计

> 核对基准：2027-01-01 / 0.7.1 共享查询与界面职责

KubeNav 按 context 管理本地 kubeconfig。Go 二进制负责目标解析、配置校验、作用域切换和子进程管理，CLI 和 TUI 复用同一套用例。可选 zsh 插件提供补全和快捷入口。

本文定义长期架构和兼容边界。对外用法以 [README](../README.md) 为入口，开发细则见[编码规则](coding-rules.md)；[MVP 方案](../.agents/specs/2026-11-26-kswitch/plan.md)保留首版的范围和验收口径。

## 核心域与模型

KubeNav 的核心域是**受管 context 的生命周期**。条目用稳定 ID 标识，来源和原 context 用于刷新匹配，摘要对应当前凭据内容。显示名称和 API 地址都不能充当身份。

- **实际生效环境**可能来自库外或多文件合并。仅在引用来源一致、对应条目通过受管校验时，才认领为该条目；查询仍可显示未被认领的实际环境。
- **整库快照**表示同一时点的记录和凭据。全局默认入口、会话环境和语言偏好都不属于快照。
- **上次探测**随条目保存。刷新和修复清空历史；接管合法外改只清除整体结论。当前文件的完整性单独判定，历史结果不能证明当前文件可用。

## 整体架构

下图展示 Go 二进制的主要调用和数据流向。实线表示调用或包依赖，虚线表示跨文件或网络边界的数据与副作用；省略了入口组装和共用类型等次要依赖。[可选的 shell 集成](#可选的-shell-集成)单独说明。

```mermaid
flowchart TB
    user["用户 / 脚本"] --> main["cmd/kubenav/main.go"]
    main --> commands["commands：组装、注册和分派"]
    cli["cli：命令声明与语法错误"]
    commands --> output["cli/output：格式解析、分流与写入检查"]
    output --> cliView
    output --> i18n
    output --> presentation
    output --> protocol
    output --> errs["common/errs：公开诊断与原因链"]
    interaction --> errs
    commands --> errs
    commands --> catalogCommands["commands/ls、commands/show"]
    commands --> currentCommand["commands/current"]
    commands --> pathCommand["commands/path"]
    commands --> editCommand["commands/edit"]
    commands --> rmCommand["commands/rm"]
    commands --> repairCommand["commands/repair"]
    commands --> useCommand["commands/use"]
    commands --> zshCommand["commands/zsh：快捷入口和条目补全"]
    zshCommand --> activation
    zshCommand --> model
    zshCommand --> cli
    zshCommand --> output
    zshCommand --> i18n
    zshCommand --> presentation
    useCommand --> activation
    useCommand --> cli
    useCommand --> output
    useCommand --> presentation
    useCommand --> kube
    commands --> nsCommand["commands/ns"]
    nsCommand --> activation
    nsCommand --> cli
    nsCommand --> output
    nsCommand --> presentation
    commands --> processCommands["commands/shell、commands/run"]
    commands --> launcher["cli/process：隔离进程适配"]
    launcher --> activation
    launcher --> cliView
    launcher --> interaction
    launcher --> presentation
    launcher --> output
    launcher --> i18n
    processCommands --> cli
    processCommands --> activation
    processCommands --> kube
    commands --> tuiCommand["commands/tui"]
    tuiCommand --> cli
    tuiCommand --> cliView
    tuiCommand --> output
    tuiCommand --> console
    tuiCommand --> presentation
    tuiCommand --> tui
    commands --> probeCommand["commands/probe"]
    probeCommand --> cli
    probeCommand --> cliView
    probeCommand --> render
    probeCommand --> presentation
    probeCommand --> output
    probeCommand --> environment
    probeCommand --> model
    probeCommand --> interaction
    probeCommand --> probe
    probeCommand --> kube
    probeCommand --> protocol
    commands --> importCommand["commands/import"]
    importCommand --> importing
    importCommand --> model
    importCommand --> cli
    importCommand --> cliView
    importCommand --> console
    importCommand --> interaction
    importCommand --> output
    importCommand --> presentation
    repairCommand --> importing
    repairCommand --> cli
    repairCommand --> output
    repairCommand --> presentation
    repairCommand --> interaction
    repairCommand --> errs
    commands --> transferCommands["commands/backup、commands/restore"]
    transferCommands --> backup
    transferCommands --> cli
    transferCommands --> output
    transferCommands --> interaction
    transferCommands --> presentation
    editCommand --> cli
    editCommand --> output
    editCommand --> presentation
    editCommand --> environment
    editCommand --> interaction
    rmCommand --> cli
    rmCommand --> cliView
    rmCommand --> interaction
    rmCommand --> presentation
    rmCommand --> activation
    rmCommand --> environment
    rmCommand --> output
    currentCommand --> activation
    currentCommand --> cliView
    currentCommand --> interaction
    currentCommand --> output
    currentCommand --> presentation
    currentCommand --> protocol
    currentCommand --> cli
    pathCommand --> environment
    pathCommand --> cli
    pathCommand --> output
    catalogCommands --> cli
    catalogCommands --> cliView
    catalogCommands --> model
    catalogCommands --> render
    catalogCommands --> presentation
    catalogCommands --> kube
    catalogCommands --> environment
    catalogCommands --> interaction
    catalogCommands --> output
    catalogCommands --> i18n
    catalogCommands --> protocol
    commands --> cliView["cli/view：CLI 人读排版"]
    commands --> console["cli/console：行式输入与本地路径编辑"]
    console --> cliView
    console --> model
    console --> interaction
    console --> presentation
    console --> i18n
    console --> output
    console --> render
    commands --> selector["cli/selector：环境与命名空间选择器"]
    selector --> console
    selector --> cliView
    selector --> environment
    selector --> activation
    selector --> interaction
    selector --> presentation
    selector --> kube
    selector --> i18n
    selector --> render
    cliView --> interaction
    cliView --> presentation
    cliView --> i18n
    cliView --> render
    commands --> protocol["protocol：机器输出与 Schema"]
    commands --> cli
    commands --> presentation
    protocol --> environment
    protocol --> activation
    protocol --> probe
    protocol --> kube
    tui["tui：全屏管理"]
    tui --> interaction
    tui --> presentation
    tui --> i18n
    tui --> render
    tui --> importing
    tui --> environment
    tui --> activation
    tui --> probe
    tui --> backup
    tui --> kube
    commands --> importing["importing：来源、导入、刷新与修复"]
    commands --> environment["environment：目录、编辑和接管"]
    commands --> activation["activation：切换、删除与会话"]
    commands --> probe["probe：单项与批量探测"]
    probe --> environment
    probe --> storage
    probe --> kube
    activation --> environment
    activation --> storage
    activation --> kube
    commands --> wiring["wiring：用例组装"]
    wiring --> storage["storage：库锁与事务"]
    wiring --> activation
    wiring --> environment
    wiring --> model
    wiring --> importing
    wiring --> probe
    wiring --> backup
    commands --> kube["kube：配置解析与探测"]
    commands --> backup["backup：备份、恢复与版本化归档"]
    backup --> environment
    backup --> localfs["common/localfs：文件系统操作"]
    importing --> localfs
    activation --> localfs
    commands --> preferences["settings：目录解析与语言偏好"]
    preferences --> storage
    preferences --> i18n
    preferences --> localfs
    commands --> i18n["common/i18n：语言与翻译"]
    render["common/render：字格与折行"]
    presentation["presentation：共享呈现"]
    console --> completion["ui/completion：本地路径补全"]
    tui --> completion
    completion --> presentation
    completion --> i18n
    completion --> render
    completion --> localfs
    commands --> interaction["interaction：共用交互步骤和详情字段"]
    interaction --> presentation
    interaction --> activation
    interaction --> importing
    interaction --> environment
    interaction --> probe
    interaction --> kube
    interaction --> i18n
    presentation --> render
    environment --> kube
    environment --> storage
    storage --> model["environment/model：环境实体和状态转换"]
    environment --> model
    importing --> model
    importing --> environment
    importing --> storage
    importing --> kube
    backup --> storage
    backup --> kube

    sources["本地及旧版 kubeconfig / SSH"] -. 导入 .-> importing
    storage -. 一致性读写 .-> store["SQLite 与私有 YAML"]
    preferences -. 读取和首次初始化 .-> settings["config.json：不随库备份"]
    backup -. 归档读写 .-> archive["备份文件"]
    kube -. 探测 .-> api["Kubernetes API"]
    activation -. 全局切换 .-> defaultConfig["全局默认软链"]
```

全局默认软链指向受管 YAML，`shell` 和 `run` 使用库外副本。`current` 按进程环境读取生效配置。配置库、备份和语言偏好是不同的持久化边界。默认语言偏好路径为 `~/.config/kswitch/config.json`；设置 `XDG_CONFIG_HOME` 时，从其 `kswitch` 子目录读取。

## 包职责与依赖

| 位置 | 负责 | 边界 |
| --- | --- | --- |
| `cmd/kubenav/main.go` | 传入参数和标准输入输出，交给 `commands.Execute`，返回退出码 | `cmd/kubenav` 只放 `main.go`；应用代码放在 `internal` |
| `internal/wiring` | 构造活动库、设置迁移备份回调、按进程环境组装各用例 | 仅依赖存储、业务模块和实体；不注册命令、处理标准流或执行业务写入 |
| `internal/settings` | 解析配置目录与活动库路径，读取和初始化语言偏好，调用 `i18n` 选择语言 | 解析路径时不创建目录；初始化偏好时复用 `storage` 的目录锁与设置文件名，终端决定何时加载 |
| `internal/commands` | 组装命令和全屏依赖，注册和分派公开命令，识别隐藏入口及语言加载例外，生成帮助与补全元数据，输出诊断并映射退出码 | 复用各命令的选项集识别离线请求，交给 `protocol` 生成 Schema，通过 `wiring` 取得业务能力，不直接依赖存储 |
| `internal/commands/shell`、`internal/commands/run` | 校验副本命名空间、解析目标和子进程参数，调用共用启动函数 | 会话生命周期由 `activation` 管理，进程适配由 `cli/process` 负责 |
| `internal/cli/process` | 启动与等待子进程，转发信号、透传标准流，显示交互提示并返回退出状态 | 通过 `Open`、`Attach`、`Close` 管理副本，不访问存储或解析命令 |
| `internal/commands/backup`、`internal/commands/restore` | 解析归档路径和恢复目标，排版结果与恢复预览，检查预览完整性后调用确认函数 | 分别使用 `backup.Backup`、`backup.Restore`，不直接读写归档或发布配置库 |
| `internal/commands/repair` | 校验参数，调用专用修复计划，排版预览与结果，按阶段返回安全诊断 | 不经普通目录选择，不直接写入救援副本和受管文件 |
| `internal/commands/use` | 按作用域选择目标，向准备与切换步骤传递同一份快照，排版结果和警告 | 写入与过期复核归 `activation`，终端选择交互方式，覆盖提示由 `interaction` 生成 |
| `internal/commands/zsh` | 处理 `__kn_env` 的参数、作用域和路径检查，输出 `__complete` 条目 | 只调用 `PrepareSwitch` 复核选择，父 Shell 的变量由插件设置；不注册公开命令 |
| `internal/commands/ns` | 检查作用域，区分直接指定和菜单选择，传递选择时的目标快照，排版结果及影响范围 | 终端获取并展示候选，`activation` 复核目标后写入 |
| `internal/commands/tui` | 校验参数和终端条件，传入终端属性恢复回调并调用 `tui.Run` | 命令中仅此包可直接依赖 `tui`，不持有屏幕或全屏交互状态 |
| `internal/commands/probe` | 区分当前配置、指定目标与全部条目，排版人读结果，处理逐项诊断和退出判断 | 探测与历史保存交给 `probe`，机器字段投影与编码交给 `protocol` |
| `internal/commands/import` | 解析来源、上下文与元数据选项，组织来源采集和菜单，排版预览并检查完整性后请求确认，按实际提交的 ID 计数 | CLI 的 SSH 前台交接由 `cli/console` 负责，匹配、去重与提交由 `importing` 负责 |
| `internal/commands/edit`、`internal/commands/rm` | 调用选择器和表单，排版预览与结果，确认后调用编辑或删除用例 | 预览不完整或操作被阻断时不确认；锁内复核和写入由用例负责 |
| `internal/commands/current`、`internal/commands/path` | 查询当前配置、提示符、单字段和路径；`current` 排版配置详情 | 裸 `path` 先于配置库初始化；提示符与单字段只读生效配置 |
| `internal/commands/ls`、`internal/commands/show` | 声明选项、查询目录、排版列表和条目详情、分派机器输出 | 不依赖根包、兄弟命令、终端组装或存储 |
| `internal/cli` | 复用命令声明和语法错误 | 不引用具体命令和业务包 |
| `internal/cli/output` | 解析命令允许的格式，分开写入结果和提示，检查短写与预览完整性 | 人读排版复用 `view`，机器编码交给 `protocol`；不读取输入、不决定退出码 |
| `internal/cli/view` | CLI 人读字段、颜色、宽度、帮助行排版与折行 | 只消费展示字段和呈现规则，不做业务决策，不处理机器协议或全屏绘制 |
| `internal/cli/console` | 行式提问、确认、限制预读、管理信息表单、本地路径编辑、SSH 前台检查与终端恢复 | 表单使用 `environment/model` 校验名称，路径扫描交给 `ui/completion`，不提交业务写入 |
| `internal/cli/selector` | 环境与命名空间选择、屏幕与编号菜单回退、候选刷新和目标快照传递 | 终端注入输入能力和候选来源；选择器不写入配置，不依赖命令、终端组装、存储或全屏管理应用 |
| `internal/tui` | 全屏事件循环、目录与焦点、输入与确认、任务取消、SSH 屏幕交接 | 通过 `Backend` 接收业务能力；不解析 CLI 参数或机器输出，不依赖存储 |
| `internal/protocol` | 将目录、当前配置和探测结果投影为机器字段，编码 JSON/YAML、生成 Schema | 不解析命令、不处理本地化与诊断、不访问存储；业务包不引用协议类型 |
| `internal/presentation` | CLI 和全屏共用的提示、样式角色和显示文本处理 | 复用通用排版能力，不选择译文、不操作屏幕和标准流 |
| `internal/ui/completion` | `cli/console` 和 `tui` 共用的本地路径扫描名额、请求取消、候选和反馈 | 依赖 `presentation` 及通用路径、翻译和排版能力。只枚举本地路径，不读取配置内容或调用业务用例 |
| `internal/interaction` | 从业务数据生成两端共用的详情、预览与诊断；通过回调收集来源、上下文和元数据 | 不依赖具体命令、屏幕、存储或机器协议；导入决策、批次执行、事务和写入仍归业务用例 |
| `internal/activation` | 默认入口、生效配置、切换、命名空间、隔离会话和删除复核 | 复用环境读取和存储事务，先默认锁再库锁；不依赖命令或终端层 |
| `internal/environment/model` | 条目、管理信息、来源、探测历史和配置状态转换 | 只依赖标准库，不读文件或调用业务用例 |
| `internal/environment` | 目录、筛选、精确定位、元数据编辑、受管文件校验与外改接管 | 查询只读，接管复用调用方事务和 kubeconfig 校验；更新目录摘要、重置探测整体结论，不重写 YAML |
| `internal/importing` | 来源读取、导入决策、刷新、修复和 SSH 连接 | 通过接口使用默认锁，事务成功后返回实际写入的 ID；`decision.go` 只处理数据 |
| `internal/probe` | 单项与批量探测、取消、整体判定和历史保存 | 通过接口读取生效配置；网络请求在库锁外执行，保存前复核摘要。界面决定展示与退出码 |
| `internal/storage` | SQLite、私有 YAML、库锁、摘要校验、快照清单及事务恢复 | 活动库布局和发布由这里独占；恢复提交在锁内复核目标并保留共存的偏好文件 |
| `internal/kube` | kubeconfig 解析、拆分、合并、引用校验和 Kubernetes API 探测 | 集中处理 Kubernetes 格式和探测协议；不感知配置库 |
| `internal/backup` | 备份与恢复编排、版本化归档和成员校验 | 定义 v1、v2 归档成员名和限额，消费库快照、准备恢复内容；不决定活动库布局和安装方式 |
| `internal/common/errs` | 保存公开诊断、目标标识与原因链，按主原因区分状态 | 不依赖界面、领域包或翻译，不从底层错误文本推断可展示内容 |
| `internal/common/i18n` | 语言选择、固定模板与语境翻译 | 不依赖项目内其他包。诊断选择、探测筛选名、输入别名和表格短标签由 `interaction` 组织 |
| `internal/common/render` | 字格计量、折行与裁剪 | 只处理文本，不感知终端、业务或输出协议 |
| `internal/common/localfs` | 文件系统基础操作，例如目录同步 | 不依赖任何业务包 |

### 命令归属

| 命令 | 用例包 | 同包原因 |
| --- | --- | --- |
| `use`、`shell`、`run`、`current`、`ns`、`rm` | `activation` | 管理作用域和副本生命周期；删除提交在锁内复核引用。进程标准流与退出状态由终端适配 |
| `path` | `storage`、`environment` | 只读目录，精确定位；无目标直接输出进程配置入口 |
| `ls`、`show`、`edit` | `environment` | 共享目录读模型、候选筛选和按 ID 的管理信息更新 |
| `repair`、TUI 损坏条目修复 | `importing` | 复用本地来源和 context 校验；`storage` 复核原件、保存救援副本并提交事务 |
| `import`、TUI 来源刷新 | `importing` | 共享来源读取、转换和提交；刷新按稳定 ID 绑定目标 |
| `probe` | `probe` | 负责读取配置、执行探测、取消和历史结果保存 |
| `backup`、`restore` | `backup` | 共享整库快照、归档和恢复确认边界 |

`tui`、帮助和 `__complete` 是终端入口，不另建业务包。`wiring` 构造用例，入口把各项能力分别传给消费者。探测通过自己定义的生效配置读取接口复用 `activation`，两个包不直接互相 import。导入草稿、写入计划和存储会话也通过接口使用；数据和纯规则不为此再套接口。

`environment`、`storage` 和 `kube` 都有独立职责或多个调用方，不需要造同名命令。仅给导入使用的 SSH 读取则和导入实现放在一起。

## 用例与界面

- 同一判断只有一个权威实现。改动前执行[复用检查](coding-rules.md#复用检查)。`environment` 决定候选、匹配和原文命中位置；`interaction` 定义目录字段、目标摘要与状态含义；`presentation` 处理可见字符、冲突编号与留白。终端负责焦点、按键、可用空间和绘制。选择器与目录的搜索范围差异见[环境模块](reference/modules/environment.md)。
- CLI 与 TUI 可以共享表单规则、选择逻辑和纯渲染函数。导入、刷新、删除和恢复确认直接消费结构化预览；TUI 不构造 CLI 参数，不截取 CLI 输出作为确认正文。按 ID 刷新时，所选条目消失或凭据已变化则拒绝提交。
- 需要确认的操作按「准备、确认、提交」组织。预览返回条目、计划动作、冲突和依赖等摘要，不返回 kubeconfig 正文。确认前不发布条目、备份恢复结果或切换结果；恢复允许先在私有临时目录解包校验。
- 不持库锁等待用户或远端网络。提交时在相应锁内复核目标、冲突判定和写入条件；例如导入重新计算决策、删除检查全局引用、恢复重查目标库是否为空。对已变化的条件明确报错，要求重新预览。
- SSH 读取和 API 探测等耗时操作接收 `context.Context`。TUI 支持取消相关读取和请求；取消不写入探测历史，也不截断已进入发布阶段的事务恢复。
- SSH 导入和刷新由 `importing` 管理连接及其释放。`cli/console` 检查前台交互条件并恢复控制终端属性。`commands` 为全屏入口组装前台检查回调，`commands/tui` 传入恢复回调，`tui` 在事件循环中暂停和恢复屏幕。认证由 OpenSSH 完成，不经应用转交密码。读取和选择期间不占库锁，写入确认前释放连接。

## 扩展路径

| 需求 | 扩展位置 | 应保持的边界 |
| --- | --- | --- |
| 新增 kubeconfig 来源 | 在 `importing` 接入来源识别、读取和引用解析，复用生成单 context、预览与提交的流程；界面补对应输入 | 先定义可持久化的来源标识和刷新匹配规则；同步核对 CLI、TUI（含来源刷新）和 zsh 补全；传输方式变化不应单独推动库格式升级 |
| 新增查询字段或展示方式 | 对应的用例包提供必要的结构化数据，界面决定字段顺序、选项和本地化 | 只改展示时不改搜索、来源识别或持久化；现有命令与 zsh 输出不随新增视图改变 |
| 新增会写库的操作，例如受管配置修复 | 在职责相近的用例包开发，或在有独立边界时新增包；写入沿用 `storage` 的事务 | 保护原数据，提交时复核，保持 ID、文件路径和其他操作的一致性；CLI/TUI 不各自实现写入 |
| 增加同进程界面 | 依赖相应的用例接口，界面负责输入、取消和结果展示 | `internal` 不是公开 Go SDK。若以后需要跨进程集成，再单独定义和验证协议 |

现有本地、旧版批量和 SSH 来源已共用导入流程，没必要提前做插件注册机制。新增实现如果只需一处分派，继续使用既有结构；实际出现独立调用方或重复规则时，再提取职责。可替换数据库、可动态加载来源和跨进程界面均不是当前承诺。

## 配置库与外部文件

- 库内以稳定 ID 标识条目。同名 context、同名显示名称或同一 API 地址都不能作为唯一键。重复导入和按来源、context 刷新由目录规则判定；刷新保留 ID、路径和管理信息，清除不再代表新配置的探测记录。
- SQLite 存目录记录和摘要，不存凭据正文。每个条目的凭据正文在 `configs/<id>.yaml`，文件权限为 `0600`。管理信息更新只提交数据库变更；更换凭据时通过 `storage` 一起更新文件、摘要及目录记录。
- 库锁协调 KubeNav 进程；SQLite 和 YAML 的跨资源写入走同一套可恢复事务。不直接绕过 `storage` 修改受管文件。需要同时持有全局默认锁和库锁时，先取全局默认锁。
- `ls` 通过 `environment.InspectCurrent` 校验磁盘上的单 context 和引用，不接管外改、不更新目录摘要。切换、指定条目探测和整库归档会接管合法外改；`current` 查询实际生效环境，能认领时同步目录摘要。
- 原始本地 kubeconfig、远端文件和旧版 `config-*` 是导入来源，导入不改写它们。外部工具可能通过全局软链或 `KUBECONFIG` 改写受管 YAML。接管时更新目录摘要，保留上次探测时间、服务状态和版本，将整体结论重置为未知；校验失败时拒绝接管。
- 整库备份使用同一时点的 SQLite 与 YAML，保留版本和完整性校验。恢复先校验后发布，只接受空目标，保留条目 ID；备份不含语言偏好，也不会接管默认入口或当前 shell。备份包含凭据，输出权限为 `0600`。

## 切换与状态

- 刷新通过 `activation` 的默认锁保护全局引用关系，在库锁内分别核对目录和受管文件摘要。预览只检查合法外部修改，不提前接管；确认后整批一次发布。
- 全局切换由 `activation` 校验受管配置并原子更新 `~/.kube/config` 软链，拒绝覆盖普通文件。CLI 和 TUI 共用 `SwitchTarget`。交互选择须在切换、创建副本或导出路径前于库锁内核对展示时的 ID、名称和文件摘要；接管合法的外部修改不代表用户已看过修改后的配置。
- `activation.Runtime` 在库锁内核对标记、路径、进程和副本归属。缺失标记但仍使用本库登记的副本时，禁止作用域写入。副本目录 `0700`、文件 `0600`。先登记文件身份再写内容，原子改名后由实际文件身份判定来源。摘要变化时重新校验单 context 配置；清理只处理能确认归属的文件，不以摘要相同为前提。不得持锁等待子进程。
- `current` 优先读调用进程的 `KUBECONFIG`，按 Kubernetes 客户端规则合并多路径；未设置或为空才用全局默认。实际生效配置可能在库外；能读到配置也不等于它通过了库内摘要校验。
- 独立会话之外，`ns` 在同一库事务内复核摘要、重写受管 YAML 并更新目录摘要，ID、管理信息和探测历史保持不变。候选来自集群 `namespaces` 列表，失败或外部认证配置时退回库内已知命名空间加 `default`；在线读取复用探测的连接边界，不运行认证程序。库外非会话配置拒绝写入。
- 列表和详情不发起探测。探测分别读取 API 版本和检查身份；身份检查通过不代表有业务资源权限。探测不运行外部认证程序；保存结果前核对条目 ID、目录摘要和磁盘实际摘要，以免把旧凭据的结果写到刷新后的条目。
- `/version` 返回合法版本即服务可用。身份检查按 `v1`、`v1beta1`、`v1alpha1` 调用 `SelfSubjectReview`，仅在端点返回 `404`、`405` 或 `410` 时在同一个探测超时内尝试下一版。`probe.FailureReason` 统一判定：服务失败优先；服务可用时，只有身份明确失败（`401` 或匿名身份）才使整体失败。历史保存服务状态和整体结论，不保存身份诊断和尝试链。

### 可选的 shell 集成

独立进程由二进制启动，`KUBECONFIG` 和 `KUBENAV_SESSION` 只传给子进程。zsh 插件只注册补全和可改名的 `kn`，不包装主命令或接管提示符。

依赖方向是 `kubenav.plugin.zsh` → `kubenav` 二进制。Go 核心不调用插件或 zsh 执行切换；插件不读取配置库、不选择条目、不校验凭据，也不修改全局软链。将来接入其他 shell 时，只适配该 shell 的环境变量和交互，不复制切换用例。

## 活动库迁移与备份适配

1. **独立版本化。** 程序版本、活动库 Schema 和备份格式分别演进。打开活动库时按数据库版本判断，读取备份时按归档清单版本判断，不从程序版本推断格式。
2. **活动库增量迁移，备份按版本适配。** `storage` 负责按顺序迁移活动库、校验和生成 SQLite 快照、发布恢复结果。`backup` 负责归档版本识别和格式适配。各版本适配器通过统一的逻辑快照交换条目及其受管配置，不为每对版本编写转换器。读取旧格式与导出旧格式分别定义和验证；遇到未知版本或无法无损导出的数据，明确报错。
3. **只备份可迁移的持久化业务数据。** 逻辑快照保留同一时点的条目 ID、元数据、摘要和受管 YAML，排除运行时会话、临时副本、进程及锁状态。恢复不重建会话。归档格式所需的内部结构由对应版本规则决定，不直接继承活动库的全部内容。

## 兼容契约

`ls`、`show`、`current` 和 `probe` 的 [`--schema`](reference/cli/help.md#离线-schema) 从 [protocol](reference/modules/protocol.md) 实际输出类型生成，描述该程序版本的机器数据，不另设版本号。Schema 与实际 JSON 及解码后的 YAML 对照；不能用生成结果代替旧版输出兼容性验证。

活动库使用 Schema v3。v1、v2 先恢复原版本事务，活跃旧会话退出后才能升级。按磁盘内容创建并验证迁前 v1 归档，复核受管文件后将合法的摘要变化与版本升级一并提交。旧记录不根据服务状态推断整体结论。普通备份使用 v2 归档。拒绝未知格式。

| 范围 | 需要保留的行为 | 改动时如何验证 |
| --- | --- | --- |
| CLI | 0.4 移除顶层名称、`help` 子命令和 `-e`。退出码 `0` 成功、`1` 错误、`2` 取消；子进程透传状态 | 对照旧版机器数据；旧切换语法应失败且不改默认 |
| zsh | `kn` 默认转发 `use`；显式 `-e` / `--env`、`--unset` 通过 [__kn_env](reference/cli/help.md#机器协议) 由 Go 选择和校验，成功后由快捷入口导出或清除 `KUBECONFIG` | 用真实 zsh 检查快捷名、冲突、补全、失败保留原值及隔离会话拒绝 |
| 路径和 kubeconfig | 保留现有根目录选择、`KUBECONFIG` 路径次序、库外配置、相对引用的来源语义及旧 `config-*` 迁移方式；不能因本地化改变这些值 | 用多文件、软链接、相对引用和旧版文件样例验证实际生效结果；用合成样例验证外部认证标记而不运行认证程序 |
| 配置偏好 | 保留 `config.json` 和现有语言值；`KUBENAV_HOME` 仅更改库，未设置时接受 `KSWITCH_HOME`；恢复不覆盖偏好 | 用旧 JSON、两个库和隔离的 `XDG_CONFIG_HOME` 验证 |
| 配置库 | 活动库 Schema v3；旧版通过迁前 v1 归档恢复到其他空目录，不原地降级 | 对照旧版库、ID、摘要和双向恢复，验证失败保留原数据 |
| 中断恢复 | SQLite 提交标识与文件事务清单共同决定恢复方向。升级不能把旧版未完成事务当成无效垃圾，也不能在无法判断时继续写库 | 用旧版中断留下的状态验证回滚与已提交后继续恢复；若无法兼容，要求用旧版先恢复并验证拒绝路径 |
| 整库备份 | 写入 v2，兼容恢复 v1、v2 归档；校验失败或目标非空时不得覆盖原库 | 用旧版生成的归档验证条目、摘要及元数据；验证旧版拒绝新库和新归档，并能恢复迁前归档 |
| 运行平台 | macOS、Linux；Go 版本见 `go.mod`，SQLite 使用纯 Go 驱动，Race 单独启用 CGO。SSH 导入使用 OpenSSH | Linux amd64 运行测试，交叉构建并核对四平台归档；平台特有行为按需实测 |

`__complete` 输出成对的 ID 和名称；`current --prompt` 依次输出显示名称、context 和 namespace。插件通过 `__command_metadata` 查询命令与选项。`current --get-*` 每次返回一行。保留这些数据的字节语义。

`ls -o json|yaml` 是稳定机器输出：顶层为数组，字段名、类型和空值规则见 [`ls`](reference/cli/ls.md#输出机器)；空库和零匹配都输出 `[]` 并以 `0` 退出，新增字段属于兼容变更。`table` 输出、人读提示和颜色不构成脚本契约。

项目改名不迁移默认配置目录、数据库文件名、锁文件或备份包内的文件名。已有条目路径和全局软链继续可用。

解析、分派、帮助和补全元数据均使用 `newRoot` 注册的命令和选项。全局帮助和补全元数据用空业务依赖构造命令树。选项可在目标前后，`--` 终止解析。`cli.FlagCommand` 复用既有 `FlagSet` 声明，不再单独解析。

兼容的默认方向是新版本继续支持此前已发布的调用和数据格式。旧二进制能否打开新库或新备份、不同版本能否并发打开同一库，必须有对应版本的验证才可承诺。改格式、锁协议或对外协议前，写清支持方向、失败时如何保留旧数据，以及迁移后如何回退。同版本自测不能替代旧样例和跨版本验证。

## 已知实现差距

- [`repair ID --from FILE`](reference/cli/repair.md) 和 TUI 的 `F` 能修复损坏的受管 YAML，不能找回丢失的原件。原件缺失或无法安全保存救援副本时，修复会拒绝替换。
