# 0.6.2 I/O、错误处理与国际化

2026-12-30 · **规格已冻结** · 兼容基线 `v0.6.1`（`a275770`）。[路线图](../../../docs/roadmap/history.md#06x--后续架构复核)记录方向，本页维护冻结范围与验收证据。

## 冻结记录

进度跟踪：[GitHub #46](https://github.com/hzhq1255/kubenav/issues/46)。验收标准和验证证据在本目录维护，见[架构专项记录](review.md)。

- 按用户确认冻结 [PATCH 范围](#patch-范围)、架构与交互边界、[K01–K14 验收清单](#验收清单)和[分批改造计划](#分批改造计划)。接口示例、文件划分和可选共享函数允许在这些边界内收敛。
- A 批已完成。Oracle 专项复核关闭 3 项 P1、4 项 P2、1 项 P3，无 P0/P1 阻断。Oracle 核查了源码和夹具；执行方另从 `v0.6.1` 独立导出源码，在 darwin/arm64、Go 1.26.12 下复跑[定向补测](#a-批复核定向补测)，52 项通过、0 跳过。
- 冻结时 B 批已获架构放行，尚未实施。K01–K14 按候选提交逐项记录结果。基线通过不代表候选验收或发布放行。
- 冻结后如需调整范围、兼容行为或验收标准，先记录原因、影响编号和版本判定，经确认后更新规格与路线图；保留原始基线证据。

本版计划新增 `internal/cli/output` 和 `internal/common/errs` 两个生产包，分别负责 CLI 输出和安全诊断。将现有 `internal/common/locale` 迁至 `internal/common/i18n`，移除 `presentation.Bilingual`。CLI、交互式界面与 TUI 共用语言能力和安全诊断呈现规则，在展示时翻译一次。中文译文集中在 `internal/common/i18n/zh.go`。不增加第三方依赖、全局业务错误码或日志框架。

设计目标：新增命令时，开发者只需决定展示哪些数据、何时展示、输出失败后能否继续。新增错误时，业务层给出可识别的原因，界面选择可公开的内容，展示时才决定语言。本文中的接口名用于说明调用契约，实施时以最小可用接口为准。

## 全局预览图

图中箭头从调用方指向使用的能力，虚线标出绕开人读输出的专用路径。业务结果和错误返回调用方，业务包不反向调用界面。标准流由 `commands.Execute` 注入。

```mermaid
flowchart TB
    root["commands.Execute · 注入标准流、加载语言、分派"]
    root --> cmd["CLI 子命令"]
    root --> tui["TUI · 事件和屏幕"]
    cmd --> use["业务用例 · 结果、提交状态、领域错误"]
    tui --> use
    cmd --> shared["interaction · 共享字段、业务错误映射"]
    tui --> shared
    shared --> errors["common/errs · 模板、公开参数、错误链"]
    cmd -->|帮助、结果、预览| out["cli/output · 选流、检查写入"]
    cmd -->|提问、确认| console["cli/console · 提示成功后读 stdin"]
    console -->|提示| out
    root --> finish["commands · 分类、最终报告、退出码"]
    finish -->|错误、取消| out
    tui --> screen["TUI 排版与绘制"]
    out --> pres["presentation · 共享显示规则"]
    screen --> pres
    out -->|读取公开诊断值| errors
    screen -->|读取公开诊断值| errors
    out -->|文案与诊断| lang["common/i18n · Language"]
    screen -->|文案与诊断| lang
    lang --> zh["zh.go · 简体中文译表"]
    shared -->|共享展示文案| lang
    console --> completion["ui/completion · 路径补全提示"]
    tui --> completion
    completion --> lang
    cmd --> selector["cli/selector · 选择与快捷键提示"]
    selector -->|全屏文案| lang
    selector -->|行式提示| out
    out -->|消息与预览| view["cli/view · 表格、颜色、折行"]
    out -->|数据| printer["Printer · 按已校验格式分派"]
    printer -->|人读表格或详情| view
    printer -->|公开投影| encode["protocol · JSON / YAML 编码"]
    view --> writer["cli/output 提供的受检写入器"]
    encode --> writer
    writer --> stdout["stdout · 结果和帮助"]
    writer --> stderr["stderr · 提示、警告、诊断"]
    cmd -.-> machine["离线 Schema / Shell 专用入口"]
    machine -.-> stdout
    cmd -.-> process["cli/process · 原始标准流与子进程状态"]
```

`cli/view` 和 `protocol` 只看到写入接口，不导入提供该实例的 `cli/output`。JSON/YAML 共享输出控制和写入检查，跳过人读翻译与排版。伴随诊断单独走 stderr。离线 Schema、Shell 协议和子进程保留专用路径。TUI 自行管理屏幕、焦点和终端恢复。

### 依赖与调用约束

| 组件 | 输入与输出 | 约束 |
| --- | --- | --- |
| `commands` 根入口 | 为一次执行装配输出组件，归类返回值并决定退出码 | 保留离线、隐藏协议、语言加载失败等启动路径。子进程状态透传；成功 0、错误 1、取消 2 |
| 子命令 | 调用业务用例，提交展示模型或固定模板，检查返回错误 | 人读路径不直接写流、不手工翻译输出、不拼诊断前缀。保留 `ls --status` 等本地化输入解析 |
| `cli/output` | 选择流和 Printer，执行所选格式并检查写入 | 人读调用 `cli/view`、`presentation` 和 `common/i18n`；机器编码调用 `protocol`。不接收领域实体或执行提交，不导入命令、控制台或 TUI |
| `protocol` | 定义公开字段投影、JSON/YAML 编码与离线 Schema | 不选择 CLI 格式、不翻译、不读取终端状态，不导入 `cli/output` |
| `cli/view` | 按目标流能力排版，处理颜色、字格、折行与缩进 | 接收已解析的标签、值及样式角色；不选流、不判断错误类型、不重复翻译 |
| `cli/console`、行式选择器 | 请求输出提示，成功后才读取输入 | 输入、焦点和终端恢复留在各入口。全屏选择器按屏幕能力绘制 |
| `interaction` | 根据操作阶段和领域错误身份选择安全模板、共享展示字段 | 不写流，不导入 `cli`、`commands`、`tui`、`protocol` 或 `storage` |
| `common/errs` | 保存原因、固定模板、可公开参数及有序诊断 | 只依赖标准库，不翻译、不选流、不持有业务错误总表 |
| `presentation` | 共享样式角色、显示安全、折行策略；有重复的诊断呈现规则时再提取共享函数 | 复用 `common/render`。仅为实际共享规则开放 `common/i18n`、`common/errs` 依赖。不接收任意错误，不依赖业务包，不持有屏幕或输出流 |
| `common/i18n` | 语言选择、模板查找、语境回退与格式化 | 只依赖标准库，不依赖 `common/errs`，不识别领域错误、不管理终端或全局当前语言 |

`internal/cli/output.go` 现有 `ParseOutput` 将 CLI 的 `table` 表示为 `protocol.Format`。迁移时由 `cli/output` 定义 CLI 格式与支持范围，仅在编码适配处转换为 `protocol.JSON` 或 `protocol.YAML`。各入口继续把解析失败映射为原有语法错误或具体诊断。确认调用方迁完后移除旧解析分支，避免两份格式清单漂移。

### presentation 的职责

保留现有包。`v0.6.1` 的 `internal/presentation/text.go` 中，除 `Bilingual` 外的能力都有跨界面调用方。按下列边界复用，避免把每个界面都要做的事搬进一个大包。

| 能力 | 共享规则 | 仍由调用方负责 |
| --- | --- | --- |
| `Role`、`Note` | 表达提示角色与已解析的文本；`Note.Text` 不再查译表 | `interaction`、补全或界面选角色；CLI 添加 ANSI，TUI 映射主题和组件 |
| `Narrow`、`Wide`、`Indent`、`Wrap` | 共享宽度分档、缩进和最小两列折行策略。选择器和 TUI 共用 `Wrap` | `common/render` 处理字格、切分与裁剪；界面决定列宽、滚动、焦点和可见区域 |
| `PlainColors` | 只判断 `NO_COLOR` 存在或 `TERM=dumb` | CLI 按实际目标判断 TTY；TUI 独立控制屏幕。不以颜色策略判断能否交接终端 |
| `Display` | 将控制字符与 Unicode 格式字符替换为 `�` | 上游先选可公开的值；各端按字段处理，保留布局换行，TUI 另做标签转义。保留 `current --prompt`、`--get-*` 和 `__complete` 的既有字段净化，不对整段机器输出调用 |
| 拟议 `ErrorText(lang, diagnostic)` | 仅接受 `errs.Diagnostic` 的公开模板与参数，调用 `i18n` 返回单条无样式文本 | 业务适配选模板和回退，入口判定主状态、选择有序诊断；CLI 加前缀，TUI 选择弹窗或状态栏 |

`errs.Diagnostic` 在此表示只读展示值，不能通过它取得 `cause` 或任意下游 `error`。原始错误链留在包装错误上。`presentation` 不调用 `errors.Is/As` 搜索原因，不决定脱敏范围、退出码或输出顺序。若实现时该函数仅转发一次格式化调用，先验证两端确有重复的诊断呈现规则，再决定是否保留该函数和新增依赖。

`Bilingual` 移除后，普通文案直接使用 `i18n.Language`。不在 `presentation` 再包装 `Text`、`Format`、`TextContext`，不引入 Printer、控制台、资源投影、业务错误字典或终端状态。

### 文件落位与迁移对象

| 目标文件 | 从哪里迁移 | 完成条件 |
| --- | --- | --- |
| `cli/output/output.go` | 子命令中重复的选流、提示、诊断和排版调用 | 根入口装配一次；人读子命令无需自行创建 `view.UI` 或选择标准流 |
| `cli/output/format.go`、`printer.go` | `cli.ParseOutput` 和各命令重复的格式分派 | 统一解析和校验，按命令声明选择适配函数；新增数据格式无需修改业务查询和提交逻辑 |
| `cli/output/writer.go` | `cli/view/ui.go` 的首次失败、短写与停止写入逻辑 | 仅在输出组件内部创建；五处原预览调用全部替换后移除旧实现 |
| `common/errs/error.go`、`diagnostic.go` | `locale.WithMessage` 的错误链机制和 `commands/probe.Diagnostics` 的有序诊断表达 | `i18n` 不包装业务错误，根命令不再识别探测子命令的具体诊断类型 |
| CLI、TUI 诊断出口 | 原来分别调用 `Localize` 的路径 | 共用公开诊断值和译表，每次展示只翻译一次。仅发现重复规则时新增 `presentation` 诊断文件；前缀、颜色和 TUI 标签转义仍各自负责 |
| `common/i18n/language.go`、`i18n.go`、`zh.go` | 从 `common/locale` 迁移语言选择和译表，收回 `presentation.Bilingual` 的内联译文 | 语言选择、通用查找和中文译表各有归属；无旧包转发层或双份译表 |

领域包继续定义自己的错误。`environment/model` 只依赖标准库，`storage`、`kube` 等现有依赖限制不放宽。首批由界面适配代码构造诊断，无需业务包统一导入 `common/errs`。

## 多格式数据输出

`Output` 提供消息与数据两类入口。提示、预览、确认和诊断走消息入口。数据入口接收已校验的格式和已准备好的数据，选择一个 Printer。0.6.2 只接入已有格式，用包内函数分派，不引入统一资源接口、插件注册或全局可变表。

### 每个命令声明支持范围

| 命令 | 省略 `-o` | 显式 `-o table` | `-o json` / `-o yaml` |
| --- | --- | --- | --- |
| `ls` | 目录表格 | 接受 | 条目数组，保留筛选、排序和空数组语义 |
| `show` | 人读详情 | 拒绝 | 单条对象，与 `ls` 元素同形；按完整 ID 或唯一精确名称定位，不弹选择器 |
| `current` | 当前配置详情 | 拒绝 | 单个对象；保留与 `--prompt`、`--get-*` 等选项的互斥检查 |
| `probe` | 人读探测结果 | 拒绝 | 有结果时按数组输出，保留部分成功、无结果及逐目标诊断规则 |

1. **解析与校验**：保留“是否显式传参”和原始值，不能先把省略、空值和 `table` 合并。按命令校验 `-o`、`--output`、`--output=`、大小写和空白。非法格式须在读交互输入、发起探测或写历史之前拒绝。
2. **选择目标并执行业务**：命令按模式决定交互与匹配规则。保留 `show` 精确定位后读取详情的步骤，分别处理 `probe` 当前配置、指定目标和全部目标。格式化不得引起额外查询、探测或历史写入。
3. **准备数据**：命令或共享展示适配代码只构造选中的人读模型或公开投影。`ls` 先取得 `DefaultID()`，在调用 Printer 前完成 `protocol.Entries` 对 `ConfigPath` 的调用。优先复用 `Entries`、`ProjectCurrent`、`ProjectProbe`，保留空数组和无数据输出的区别。
4. **分派与写入**：人读 Printer 交给 `cli/view`；JSON/YAML Printer 复用原编码器，不重新序列化、不插入样式、标题或额外换行。任何失败都不得回退到另一种格式。stdout 已写入部分字节时，不再向其中追加诊断或重复整份结果。

### 扩展点与边界

Printer 只接收准备好的数据、指定的受检写入目标和必要的展示参数。禁止读取 stdin、访问文件或网络、触发选择与确认、执行业务、修改状态或重试。写入后返回结果，由命令结合业务状态处理，根入口决定退出码。未来模板文件也由上游读取和校验。

| 路径 | 隔离要求 |
| --- | --- |
| 行式菜单、提问、预览、确认 | 由控制台或选择器控制输入时机，复用消息入口的写入检查，绕开数据 Printer |
| SSH 交接、本地路径编辑、全屏选择器、子进程 | 保留真实文件描述符和原始流。仅在具体输出操作内包装目标，禁止全局替换 `Console.Out` 或用宽度、颜色推断终端可交接 |
| TUI | 独立处理焦点、输入、任务、暂停恢复和重绘；不导入 CLI 或 `protocol`，不解析 CLI 文本，测试也不注入 Printer |
| 离线 Schema、Shell 协议 | 保留专用入口及原始字节契约，独立验证写入与退出行为。保留各协议已有的字段净化，不新增人读样式、翻译或统一过滤 |

仅 `run`、`shell` 按既有子进程契约透传标准流。SSH 认证交接期间由 OpenSSH 直接与控制终端交互，KubeNav 不截取、翻译、记录或转发认证内容。远端读取的 stdout 是有大小限制的配置输入，不能作为用户输出；SSH stderr、远端正文和凭据均不得出现在提示、诊断、日志或机器字段中。详见[导入契约](../../../docs/reference/cli/import.md)。

新增一种机器格式时，只需定义格式参数与适用命令、接入处理公开投影的 Printer，并补帮助与兼容测试。Printer 不接收原始 kubeconfig、领域对象、存储句柄或业务回调。未来模板以 JSON 的公开字段名、顶层数组或对象、空值和嵌套结构为准；不能通过 Go 字段名或方法访问额外数据。

`go-template`、模板文件、`custom-columns` 和 `jsonpath` 按后续 MINOR 评估。开放前单独决定模板来源、函数白名单、缺失字段、执行和输出限制、解析及渲染失败行为。本版不添加这些格式的生产常量、帮助项、补全或依赖。

## 标准流与写入失败

遵循[终端规范](../../../docs/design.md)及各命令既有例外。`cli/output` 接收 stdout、stderr 和本次语言。普通结果和帮助默认送 stdout，菜单、预览、确认、警告、取消与错误默认送 stderr。先核对例外，再迁移，避免改变脚本读取的内容。

### 命令调用契约

| 操作示意 | 命令提交什么 | 谁处理结果 |
| --- | --- | --- |
| `Info`、`Successf`、`Warning` | 固定英文模板、公开参数 | 输出层按语义选流、翻译、排版。命令返回写入错误或停止依赖该提示的后续步骤 |
| `Table`、`Details`、`Preview` | 标题键、按序字段、原始值、角色、必要的列优先级 | 输出层选择模板，`cli/view` 按实际可见宽度布局。命令不能借回调取回原始 writer |
| `Confirm` | 固定问题和参数，由控制台调用输出层 | 仅在问题与默认选项完整显示后读取 stdin；控制台区分用户拒绝、EOF 与 I/O 故障 |
| `Error`、`Cancelled` | 已分类的错误或有序诊断 | 仅由最终报告入口调用。先确定退出状态，再尝试写 stderr；失败不递归 |

表格标签使用译文键，条目名、路径、Context 等实际值按原值传递。例如名称恰好为 `Import` 时，表头可翻译，名称不能变成「导入」。固定状态标签与普通字符串显式区分。命令决定字段、顺序和业务侧优先级，`ls`、`probe` 的专属布局仅处理展示模型；公共组件不按命令名分支。

### 导入的完整路径

```mermaid
sequenceDiagram
    participant C as 导入命令
    participant B as importing
    participant O as cli/output
    participant I as cli/console
    C->>B: 生成计划
    B-->>C: 计划生成成功
    C->>O: 展示预览字段
    alt 预览不完整
        O-->>C: 写入失败，停止，不读取确认
    else 预览完整
        C->>I: 请求确认
        I->>O: 显示问题及默认选项
        alt 问题未完整显示
            I-->>C: 写入失败，不读取 stdin
        else 用户确认
            I-->>C: 已确认
            C->>B: 锁内复核并提交
            alt 提交成功
                B-->>C: 实际写入 ID
                C->>O: 按实际 ID 报告结果
            else 复核或提交失败
                B-->>C: 返回错误，保留提交阶段信息
            end
        else 用户取消
            I-->>C: 取消，不提交
        end
    end
```

图示从计划成功进入预览。计划生成、复核或提交失败时保留阶段信息。报告前区分未提交、明确成功、部分成功和提交结果未知。仅明确成功后通知失败可报告“已完成、显示失败”；部分成功只列已确认的结果，未知时明确说明无法确认。不得因显示失败重试或回滚。

### 写入与失败优先级

每次语义操作独立记录首次写入错误，短写按失败处理，失败后停止该次输出。包装前按原始目标流取得宽度和颜色能力。诊断使用独立操作，stdout 失败不能使 stderr 静默失效。先向各入口注入故障，记录输出流、错误、输入余量、退出码和实际副作用。

| 阶段 | 基线线索 | 处理规则 |
| --- | --- | --- |
| 普通结果、详情、帮助 | `commands/probe/output.go` 的人读结果、`commands/ls/layout.go` 有未接收返回值的输出 | 核对外层是否已记录错误。对遗漏路径，在调用方能决定下一步的位置报告首次失败。按目标流判断终端能力 |
| 菜单、提问、预览 | `commands/import/menu.go` 输出选项后调用 `Ask`；`cli/view.PreviewWriter` 已检查短写 | 菜单或提示未完整显示时，停止读取依赖这段内容的输入。预览失败不得确认或提交，保留终端恢复行为 |
| 提交后通知 | 导入、修复、删除、恢复的成功提示；探测可能已保存历史 | 分开记录业务提交与显示结果。禁止自动重试、回滚或把已提交描述成未执行。重开临时库核对状态 |
| 机器与 Shell | `current --prompt` 与 `--get-*` 的写入返回值处理不同；另查 `path`、隐藏入口、JSON/YAML 和 Schema | 原入口或 `protocol` 写原始数据。失败时不向数据流追加诊断；核对调用脚本如何使用退出码 |
| 诊断、子进程、全屏 | `commands/dispatch.go`、`cli/process`、`tui` | stderr 故障不递归打印，不覆盖主错误或取消。子进程透传、全屏事件循环与屏幕恢复留在原入口 |

### 冻结条件

A 批已核对下表、诊断清单和交互隔离测试设计。实测见 [A 批基线记录](#a-批基线记录)，候选行为以 [PATCH 范围](#patch-范围)为准。只有能证明违反既有契约的行为变化才纳入 PATCH；其余保留旧行为或移至后续版本。

| 路径 | 基线线索 | 核对重点 |
| --- | --- | --- |
| `import` | 保存计数、无变更提示写 stderr，部分写入结果未检查 | 分别模拟已保存、无变更和 stderr 不可写，核对实际 ID、退出状态与是否还能报告 |
| `rm`、`restore`、`backup` | 成功通知未检查写入结果 | 分别核对删除、恢复、归档结果；`rm` 预览前可能已通过 `Reconcile` 接管摘要，单独记录 |
| `repair`、`ns` | 已返回提交后写入错误 | 对照已生效状态和退出码；`ns` 编号菜单前保留 `Peek(1)` 探测 EOF，验证无输入时不访问集群 |
| `use` | `PrepareSwitch` 可能已接管外改，随后才警告和切换 | 分开验证接管后警告失败、切换失败和切换后结果失败，不能将所有提示都设为阻断条件 |
| `probe` | 机器结果写失败先于逐目标诊断返回 | 叠加目标失败与 stdout 失败，记录结果字节、主诊断、历史写入和退出状态 |
| `current` | `--prompt` 忽略写错误，`--get-*` 返回写错误 | 分别验证调用脚本、空输出与断管，不统一改成退出 1 |
| 事务恢复 | `storage/transaction.go` 存在无法确认提交结果的路径 | 故障注入后重开临时库，分别记录当时可确认的结论与恢复后状态 |

只有后续输入或操作依赖的提示未完整显示时才阻断对应步骤。缓冲预读与逻辑消费分别记录；未确认时断言没有执行目标提交，另查预览前已发生的副作用。

- `cli/view.IsTerminal` 依赖真实终端文件。探测能力必须早于包装，分别检查 stdout、stderr、stdin；不能拿排版宽度替代 SSH 前台进程组检查。
- 普通帮助与根帮助也应用同一策略。`commands/dispatch.go` 中帮助回调没有错误返回值，需由本次分派保存首次写失败，在分派返回时检查，禁止跨调用共享。
- 操作入口按阶段明确主结论，分别记录业务结果和输出结果。按上表核定组合失败的优先级。错误链用于追踪和有明确语义的分类，不得由次要原因改写取消、子进程状态或主诊断。
- JSON/YAML 通过统一数据入口检查写入。离线 Schema、`__complete`、`__command_metadata`、`__kn_env`、`current --prompt`、`current --get-*`、`path` 各自验证完整写入。`run`、`shell` 继续直接使用原始标准流。TUI 与全屏选择器不接入 CLI writer。

## 错误与诊断

1. 领域保留失败原因和可识别类型。入口按操作阶段选取可公开的信息；CLI/TUI 共有的判断放入 `interaction`。未知下游错误使用该阶段的安全提示，仅在错误链中保留原始原因。禁止将未审查的 `err.Error()` 作为模板或参数。
2. `common/errs` 保存原因、固定英文模板和安全参数，保留 `errors.Is/As`。入口先选定可公开的诊断值或安全回退，CLI 和 TUI 遵循同一顺序：按语言取模板 → 代入参数 → 得到无样式文本。各端再转义、排版。迁移后删除对应的二次 `Localize`。若仅需调用 `lang.Format`，无需额外包装函数。
3. `commands/dispatch.go` 按错误身份分类，不依赖 `probe.Diagnostics`。多行诊断携带有序模板和参数，逐行翻译后输出。探测命令仍决定逐目标结论；保留部分结果、目标标识和既有前缀。取消使用中性文案，最终诊断写入失败不递归报告。
4. `kube/namespace.go` 的长度与字符校验作为首个结构化错误样例。领域提供失败原因与参数，保留原英文 `Error()`；由界面层选择模板。验证所有入口后才移除 `locale.namespaceErrorText` 的英文前后缀解析。`common/i18n` 不导入业务包。

### 错误模型与公开边界

A 批为现有公开诊断逐项记录来源、触发阶段、身份、允许公开的参数、双语期望和机器字段用途。D/E/F 批按下表迁移；各入口完成对照后才能移除对应 `Localize` 路径。

| 类别 | 迁移规则 |
| --- | --- |
| 已有哨兵或类型 | 保留身份，按操作阶段映射；相同文本的无关错误不得命中 |
| 缺少身份的固定错误 | 如 `kube/config.go`、`activation/remove.go` 中临时创建的错误，在所属包补稳定身份或在明确来源处映射，保留原具体双语说明 |
| 动态模板 | 按类型提取允许公开的参数，先选译文再填值 |
| 未知原因 | 使用阶段安全回退；外层已有安全说明时禁止用 `errors.As` 穿透查找更深的诊断 |
| 启动例外 | 语言尚不可用时保留既有双语回退，单独登记并测试 |
| 机器字段 | `protocol` 独立维护 `configProblem` 等公开值，核对 `ConfigProblem.Error()` 来源；禁止直接采用界面翻译、通用回退或包装后的字符串 |

| 能力示意 | 约束 |
| --- | --- |
| `errs.New`、`Newf` | 仅用于自有公开诊断，固定模板与参数分开存放。普通内部错误继续使用标准库 |
| `errs.Wrap`、`Wrapf` | 原因只用于追踪和分类。`Error()` 提供安全的英文表达，不拼接原因；`Unwrap()` 恢复原始链。不要把空原因包装成虚假失败 |
| `errs.Diagnostic` | 只读取得固定模板及已审核参数。禁止传入任意错误对象、配置结构、未经筛选的外部响应或可变敏感数据 |
| 有序诊断 | 保留每项目标标识、公开模板、参数和必要原因。顺序由业务结果决定，不通过拆分换行字符串恢复结构 |
| 诊断呈现（可选 `presentation.ErrorText`） | 逐条本地化已选定的安全诊断。未知原因由入口选择固定回退，禁止以 `err.Error()` 兜底。多行按项处理，不把整段当成单个翻译键 |

公开范围由了解操作的入口决定。外层明确提供的安全说明优先，不能为了给出更多细节穿透包装、展示内部原因。聚合清理错误时逐项审核，禁止直接展示合并后的错误字符串。`presentation.Display` 与 TUI 标签转义负责显示安全，无法替代脱敏。

### 迁移样例

- **探测**：`interaction.NewProbeRow` 当前用 `errors.New(lang.Text(...))` 重建错误。先用 `TestProbeDiagnosticUsesErrorIdentity` 固定“真实哨兵被包装”和“文本相同的无关错误”的区别。迁移后分别验证底层身份和最终中英文文本。未读取目标与历史未保存使用不同提示。`probe.FailureReason` 继续决定整体结论，`commands/probe` 保持机器结果与逐目标诊断分流。
- **修复**：预览失败不得泄露路径或 YAML；提交失败不得误报为预览失败。替换 `interaction/repair.go`、`tui/actions.go` 的 `locale.WithMessage` 时保留可追溯原因。未知错误和取消走不同路径。
- **命名空间**：领域用可识别的原因区分长度超限与字符非法。界面只向 `%q` 传递允许公开的名称，英文模板与中文译文分别验证引号和控制字符。`errors.As` 识别原因，不从翻译结果反推输入。
- **根入口**：`commands/cli.go` 的延迟 `Localize` 只在旧路径仍需要时保留。按入口迁移并验证每条信息只翻译一次，最后清理旧包装及字符串解析。语言偏好读取失败和离线路径沿用现有启动规则。

## 国际化

**界面只提交英文原文键、语境和参数。** 本版提供英文与简体中文。未来新增语言时，在 `common/i18n` 内增加该语言的译表、选择规则和测试；已有界面调用无需再传一份译文。禁止把 `Bilingual` 改名为接收两种文案的 `I18n`，也不为尚未支持的语言添加空文件或配置值。

### 语言选择与调用契约

`language.go` 保留 `Select` 的输入和回退规则。根入口按本次执行选择 `i18n.Language`，传给 CLI 和 TUI；并发任务沿用所属会话的语言。`auto` 按 `LC_ALL`、`LC_MESSAGES`、`LANG` 取首个非空值，沿用旧版语言标记解析，未匹配时回退英文。显式无效设置仍报错，不能当作自动选择或缺失译文处理。

| 调用示意 | 用途 | 边界 |
| --- | --- | --- |
| `lang.Text("Reading…")` | 固定文案 | 仅查键，不翻译用户提供的值 |
| `lang.Format("Imported %d entries.", count)` | 动态模板 | 先选译文再填参数，允许不同语言调整语序 |
| `lang.TextContext(i18n.Heading, "Entries")` | 同词异义、长短标签 | 语境译文 → 该语言默认译文 → 英文原文 |
| `lang.Format` 或按需提取的 `presentation.ErrorText(lang, diagnostic)` | CLI 与 TUI 的安全诊断 | 只格式化已选定的公开诊断值，不把错误链交给呈现层或译表 |

`i18n.go` 统一查找和格式化。英文直接使用原文键，其他语言按所选译表查找。中文默认译表和少量语境差异只维护在 `internal/common/i18n/zh.go`。不设置可变的全局当前语言。测试可使用内存中的第三份样例译表验证分派和回退，不向用户开放该语言。

### TUI 与交互式界面

| 界面 | 必须覆盖的文案 | 保持的行为 |
| --- | --- | --- |
| TUI 主界面、导航、帮助 | 标题、列表、详情、空状态、过期提示、快捷键说明 | 保留真实按键、焦点和选中项；按译后字格计算布局 |
| TUI 表单、弹窗、异步任务 | 校验、确认、加载、写入、取消中、刷新失败、任务结果 | 操作名与用户值分开；重绘不重复查询、提交或翻译已生成的文本 |
| 行式输入、导入向导、SSH | 来源、默认值说明、预览、确认、终端恢复和自有连接提示 | 由控制台控制读取，保留确认别名及默认选择。认证由 OpenSSH 直接处理；远端读取与 stderr 按导入契约隔离 |
| 编号与全屏选择器 | 搜索、筛选、分页、无匹配、无效输入、退出帮助 | 保留编号、快捷键及匹配规则；不经数据 Printer |
| CLI 与 TUI 路径补全 | 查询中、候选截断、无匹配、路径过长、粘贴限制、读取失败 | `ui/completion` 共用文案；路径和候选原值不翻译，Tab、Esc 行为不变 |

每段文案指定一个翻译位置：行式消息由 `cli/output` 解析，屏幕组件在绘制前解析，共享组件已经生成的展示文本只排版。路径编辑等需要返回的错误保留安全模板到最终诊断出口。快捷键说明可复用操作名；语序依赖语言时使用整句模板，将按键作为参数。

翻译范围包括帮助、参数错误、业务诊断、成功、警告、取消、提问、确认和进度提示。语言尚不可用时沿用原启动回退。命令、选项、名称、路径、实际字段值、机器枚举、子进程原文不翻译。既有中文输入别名按兼容契约保留。

基线生产代码有 78 次 `presentation.Bilingual` 调用，分布在 77 行，`tui/navigation.go:54` 同行两次。按调用点迁移：TUI 63、`cli/console` 6、`ui/completion` 6、`cli/selector`、`interaction`、`commands` 各 1。另查直接判断语言的分支，区分文案、输入兼容和布局。`settings` 与 `locale` 的启动双语提示保留原显示顺序，中文部分从 `zh.go` 取得；`是`、`服务可用` 等输入别名保持原适用条件。先迁移无冲突的固定文案，再处理以下例外：

| 情况 | 代码中的例子 | 建议 |
| --- | --- | --- |
| 同文同义 | `Search and filters` 已有「搜索与筛选」 | 直接复用原键；缺失的固定译文补入 `zh.go` |
| 同文异义 | `Entries` 对应「条目数」和「条目」；`Navigation` 对应「移动」和「导航」；`Close and quit` 对应「退出」和「关闭与退出」 | 保留默认译文。只对差异项在同一文件维护带语境的译文，按含义命名，如“帮助章节标题”，避免按 CLI/TUI 复制整张表 |
| 长短标签 | `unexpected service HTTP status` 的筛选全称与表格短称不同 | `interaction` 选择展示语境，译文取自 `zh.go`。短标签不得变成筛选别名，保留「服务可用」 |
| 动态参数 | `tui/task.go` 的操作失败标题 | 先选模板，再填入已本地化的操作名。保持英文大小写规则，不翻译用户数据，不把拼接后的句子作为键 |
| 排版 | `cli/selector/selector_panel.go` 的空格与空串 | 核对标点和间距规则，避免向译表加入无语义的空白键 |

### 先用 Entries 验证语境方案

计数处继续用默认键，章节标题请求指定语境。英文返回原文；中文先查特定语境，再查默认译文，最后回退原文。对已知歧义项用固定期望检测遗漏，防止回退掩盖错误。语境从 `Heading`、`Short` 等有限常量开始，只在真实冲突出现时扩充。缺失键检查与运行时回退分别验证。

| 调用语境 | 英文 | 简体中文 |
| --- | --- | --- |
| 数量标签 | Entries | 条目数 |
| 帮助章节标题 | Entries | 条目 |

`Text` 只查固定键。`Format` 先翻译模板，后格式化参数；检查参数位置、数量、类型和字面百分号。`TextContext` 只处理已登记的差异。若参数本身是可翻译的状态或操作标签，显式指定其语义，先解析该标签，再代入外层模板。不能把整句结果再次送入查表流程。

不新增 `zh_cli.go`、`zh_tui.go`、外部资源加载器或全量消息 ID。`zh.go` 基线 626 行，迁移前后记录条目数、行数和增长原因，按[架构治理门禁](../../../docs/release.md#架构治理门禁)复核。删除旧键前须排除动态引用及兼容用途。

## 验收清单

复查修复见 [PR 复查与子项证据](review.md#pr-复查与子项证据)。初次候选 `08e7ab4` 的[逐项证据与覆盖率差距](review.md#i-批候选验收)对应 [PR #47](https://github.com/hzhq1255/kubenav/pull/47)。勾选仅表示该候选功能验收通过，发布另行判定。

历史 13 条验收另行保留。每项勾选时记录提交、测试名或批次、验证结论和保留例外。

- [x] K01 输出错误：验证命令人读输出统一经 `cli/output`；向 `ls`、`probe`、帮助等路径注入首次失败、部分写入后失败及无错误短写。核对返回值、双流和写入次数，stdout 失败时 stderr 仍能报告。提交后另验持久化状态。
  - [x] 另用旧版和候选二进制对照真实断管，区分写入返回错误和 `SIGPIPE` 终止；不全局修改信号处理。逐项核对冻结条件表。
- [x] K02 多种输出：对照 `v0.6.1` 的 16 个公开命令及受影响的隐藏入口，核对双流、退出码、重定向和子进程透传。逐格验证四命令格式矩阵、空值、非法格式和交互输入余量。中英文与 TTY 切换不得改变机器字节。每项拟改变的失败行为都有基线和版本判断。
  - [x] 给 `current --prompt`、`--get-*`、`__complete` 输入含换行、控制字符和 Unicode 格式字符的字段，对照替换字符、字段顺序及行数。JSON/YAML 保持原编码和字段值；`run`、`shell` 的子进程字节不被界面替换。
  - [x] 仅在测试中将同一份公开投影交给替代 Printer，验证字段范围、调用次数和写失败传播；未选中的展示模型不得求值。生产 CLI 仍拒绝 `go-template`，帮助和补全不得声明新格式。
  - [x] 对照 `show`、`probe` 人读选择与机器精确匹配。格式非法、选择取消或按契约无数据可输出时不调用 Printer；合法空数组仍须编码。替换或中断 Printer 不增加查询、探测或保存次数。
- [x] K03 菜单与确认：菜单、提示、预览和确认不调用数据 Printer；分别中断，验证未消费依赖该输出的答案、未执行目标提交、终端已恢复。区分 `ns` 预读、取消和 EOF，单列摘要接管。
  - [x] 单独让菜单标题或候选行写错一次，后续流恢复可写。候选版不得提示或读取依赖答案。`rm`、`use` 逐项核对外改摘要、实际文件和默认入口，详见[定向补测](#a-批复核定向补测)。
  - [x] 对照真实终端与模拟依赖下的路径编辑和补全、SSH 暂停恢复、选择器与 TUI 焦点、缩放、取消及重绘；重绘不重复执行业务。
- [x] K04 多行诊断：探测混合成功、失败、保存失败时，结果与逐目标诊断分流且顺序不变；stderr 自身失败不递归、不遮盖主错误。
- [x] K05 错误包装：用同一组失败样本验证 CLI 与 TUI 的中英文安全诊断；检查参数错误、嵌套原因、取消、清理失败、启动回退及子进程状态。原始错误可识别，每条自有诊断只翻译一次，主诊断不重复。
  - [x] 按建连、打开、读取、上下文选择和终端恢复分开验证取消与清理失败。覆盖 `CollectImport`、`commands/import` 提前取消转换、根入口及 TUI `runTask`，防止次要原因改变主状态。另验业务失败叠加写失败、子进程非零叠加清理失败、提交成功叠加刷新失败。
  - [x] 直接命中译表的匿名错误也要验证身份：同文不同来源、合法包装、外层明确说明、未知下游错误各有反例。不得凭文本相同公开内部原因。
- [x] K06 动态错误：命名空间超长、非法字符、带引号输入在中英文相关入口展示正确；翻译不再解析完整英文错误，依赖检查通过。
- [x] K07 内联双语：逐项核对 78 次原调用，移除 `presentation.Bilingual` 的定义及调用。用固定期望验证同词异义、长短标签、旧别名、动态参数与中英文回退。
- [x] K08 单文件译表：中文译文统一维护在 `zh.go`；对照 60/80/120 列、CJK、组合字符、空值、非 TTY、`TERM=dumb`、`NO_COLOR` 未设/空值/非空及双流终端能力不同的情况，核对帮助、摘要、选择器、表格与错误提示。
- [x] K09 安全诊断：用合成凭据、配置片段、控制字符及下游错误验证 CLI 双流和 TUI 展示，检查脱敏与转义，保留合法路径与机器字段。
  - [x] 用损坏 YAML、文件缺失、权限 0644、失效引用对照两版 `ls`、`show` 的 JSON/YAML，验证 `configProblem`、`configPath`、`status`、双流和退出码。固定同一路径比较；若旧值与安全边界冲突，暂停该项单独裁决，禁止静默替换协议值。
  - [x] 在 SSH stderr、远端正文及认证夹具中放置不同合成标记，检查 CLI、TUI、机器字段和日志均不泄露。保留超限、超时、安全错误及正常导入正例。
- [x] K10 自动检查：为新增包依赖方向、命令绕过输出层、内联双语、固定译文缺失和占位符不匹配补正反例。动态文案按行为测试；规则不得误伤机器协议、子进程和合法的同文异义。
  - [x] 拒绝 TUI 依赖 CLI 或 `protocol`、输出包反向依赖控制台或选择器。用替代 Printer 验证接口不暴露 stdin、业务回调或原始终端。

- [x] K11 TUI 国际化：两种语言分别覆盖导航、帮助、表单、弹窗及异步任务的正常、空数据、取消和失败状态。缩放后提示可读，焦点与快捷键保持可用。
- [x] K12 交互国际化：逐项验证编号菜单、全屏选择、导入向导、路径补全、SSH 自有提示与确认问题。验证无效输入、EOF、提示写失败及终端恢复。OpenSSH 直接控制认证交互，应用不捕获或转发；仅 KubeNav 自有提示随语言变化。
- [x] K13 行为一致性：同一合成数据、相同操作和两种语言下，比较选中 ID、输入余量、提交结果、退出状态、机器字节及子进程透传。中文专属输入别名单独按旧版验证。
- [x] K14 国际化完整性：验证 `auto` 优先级、显式无效设置、启动回退、样例第三语言、并发会话隔离和语境缺失回退。检查旧包引用、内联译文、动态拼键、漏译与占位符，输入别名和合法排版有正例。

## A 批基线记录

2026-12-30，`v0.6.1` / `a275770`，darwin/arm64，Go 1.26.12。以下为旧版实测，K01–K14 仍需对照候选版本。使用隔离 HOME、临时库和合成条目，探测目标仅指向本机 `127.0.0.1:1`。临时测试位于标签导出副本，未改仓库测试。

### 写入故障与副作用

在 `tests/integration` 临时用例 `TestBaselineA` 中复用 `commandtest.Isolate`，调用 `commands.Execute`。指定流从首个非空写入或下表匹配点开始持续返回 `(0, io.ErrClosedPipe)` 或 `(len(p)-1, nil)`。两列分别为两次独立执行的退出码。确认输入 `y`，编号选择 `1`，均带换行。

| 命令与故障点 | 显式写错 | 无错误短写 | 观测结果 |
| --- | ---: | ---: | --- |
| `use` 编号菜单 stderr | 1 | 0 | 初始无默认。写错剩 2 字节，随后 `current --get-namespace` 返回 1；短写剩 0 字节，已切换到 `team` |
| `use ID` stdout，或外改后 `Config changed` 警告 stderr | 0 | 0 | 两种故障均切换成功，读回 `team` |
| `import --no-edit` 的 `Saved` / `No changes` 提示 stderr | 0 | 0 | 首次保存后库内 1 条；再次导入仍为 1 条且未消费确认 |
| `edit`、`rm` 成功通知 stdout | 0 | 0 | 分别读回新名称、目录为空。删除目标须为非默认条目；首次用默认条目被拦截，未命中写入点 |
| `backup`、`restore --to` 成功通知 stdout | 0 | 0 | 归档存在；另一个恢复用例从目标库读回条目 |
| `ns team-a`、`repair ID --from …` 成功通知 stdout | 1 | 0 | 读回 `team-a`；修复后的文件已替换损坏内容 |
| `ls`、`show ID`、`current` 人读及根帮助 stdout | 0 | 0 | 写错后仍尝试多次写入 |
| `ls -o json`、`ls -o yaml`、`current --get-context`、`path` stdout | 1 | 0 | 短写没有传递到退出状态 |
| `current --prompt` stdout | 0 | 0 | 与单值读取的显式写错行为不同 |
| `probe --all -o json` stdout | 1 | 1 | 两次均已保存 `network unavailable`。stderr 分别为 39、77 字节；退出码相同不能证明主诊断相同 |

短写和显式写错的目标行为见 [PATCH 范围](#patch-范围)。上表只记录旧版结果，不能用候选状态替换基线。

### 二进制与存储对照

- 实际二进制使用子进程启动前已关闭读端的管道。`use demo`、`ls`、`ls -o json`、`show demo`、`current --prompt`、`current --get-context`、`path`、根帮助、`probe --all -o json`、`ns team-a`、`current --get-namespace` 的 stdout，以及重复导入和非法命令的 stderr 均以信号 13 终止。保留信号处理；不可用上表的应用退出码替代。`run` 子进程无输出时关闭 stdout 仍退出 0。
- 四命令显式 `--output=` 空值和 `table` 仅 `ls` 接受；均拒绝 `go-template`。JSON/YAML 均有数据，离线探测失败仍输出结果并退出 1。损坏合成配置后，`ls`、`show demo` 的 JSON 均退出 0，`configProblem` 为 `invalid kubeconfig or no contexts (content omitted)`，双流未出现合成标记。
- 原版 `TestStorageCommitFailureRollsBack`、`TestStorageCrashRecovery`、`TestRecoveryBlocksFurtherWritesOnConflict` 通过。另在副本修改首个测试：保持读锁阻止提交，`Apply` 前将测试会话的 `tx.version` 加一，令重开校验失败。返回 `commit outcome could not be recovered`，新会话核对旧数据及事务目录清理通过。这是存储层注入，不能据此推断 CLI 已正确描述未知结果。
- 定向回归通过，覆盖预览失败、取消、焦点与缩放、命名空间选择、SSH 选择清理、机器输出及退出判断。代表用例：`TestWriteRequiresCompletePreview`、`TestRepairResultWriteFailureKeepsCommittedRepair`、`TestProbeMachineDiagnosticLines`、`TestShellSelectionPreservesPipeAndRunRejectsMissingTarget`。

### 诊断迁移入口清单

对 `internal` 非测试 Go 文件按调用点检索：`.Localize(` 11 处（含递归），`locale.WithMessage(` 3 处。`errors.New(` 220 处、`fmt.Errorf(` 28 处仅作为排查范围，其中含内部错误，不能作为公开诊断数量。

| 入口（相对 `internal/`） | 迁移前必须保留 |
| --- | --- |
| `commands/cli.go:65`、`common/locale/locale.go:65` | 根出口及嵌套原因；安全外层优先，防止重复翻译 |
| `interaction/catalog.go:34` | 配置问题的人读译文与 `protocol` 原始字段分离 |
| `commands/import/menu.go:66`、`commands/import/preview.go:79`、`tui/menu.go:149`、`tui/preview.go:168` | 来源问题、预览原因及脱敏边界 |
| `commands/probe/output.go:99`、`tui/actions.go:282` | 逐目标问题及保存失败的区别 |
| `tui/batch_edit.go:118`、`tui/task.go:129` | 确认、取消、任务失败与清理顺序 |
| `interaction/repair.go:54,59`、`tui/actions.go:35` | 三处包装分别对应预览、提交和选中条目检查 |

### A 批复核：国际化与交互

基线仍为 `a275770`。在标签导出副本中用 Go AST 扫描 `internal` 非测试文件，按调用点读取字面量并与 `zhCN` 精确比对。以下计数用于决定迁移方法，不按行数或译表长度推算覆盖率。

| `presentation.Bilingual` 分类 | 调用数 | 迁移依据 |
| --- | ---: | --- |
| 已有同译文 | 2 | `tui/navigation.go:286–287` 的 `Search and filters`、`Search names, groups and tags` 直接复用 |
| 新固定文案 | 64 | 去重后 60 个英文键，同键未见不同译文。包含路径编辑的三处错误，须先移出 `errors.New(已翻译文本)` |
| 新格式模板 | 6 | `tui/actions.go:256,259`、`catalog.go:300`、`preview.go:45,194,213`，分别覆盖探测计数、目录计数、远端路径和导入数量 |
| 既有键不同译文 | 3 | `tui/navigation.go:281,290,305` 的 `Navigation`、`Entries`、`Close and quit` 按语境区分 |
| 非字面量 | 2 | `interaction/probe_status.go:36` 用短标签语境；`tui/task.go:130` 改为任务标题模板 |
| 纯间距 | 1 | `cli/selector/selector_panel.go:26` 与 `cli/view.UI.LabelGap` 核对同一标点间距规则，不新增空白译文 |

`errors.New` 和 `fmt.Errorf` 共 248 次，240 次首参为字符串字面量。其中 158 次直接命中译表（132 个键），82 次未直接命中（71 个键）。未命中的 82 次中有 52 次来自 `storage`。剩余 8 次为运行时表达式，分布在路径输入 3、探测行 3、TUI 启动 1、探测结论 1。带 `%w` 的包装、启动双语提示及内部校验必须按实际出口复核，禁止把 82 次全部当作漏译。

| 场景 | `v0.6.1` 观察 | 处置 |
| --- | --- | --- |
| `ls -o BAD`、`ls -o go-template` | 两种语言都退出 1，中文仍输出 `unsupported output format …` | `cli/output.go:19` 先填值后查键，列入格式参数诊断修复。保留退出码、原值及合法格式范围 |
| 无有效配置的 `current`、`current -o json`、`current --get-context` | 均退出 1。前两者 stderr 随语言变化，单值模式始终英文 | `commands/cli.go:58–65` 与 `skipLanguage` 测试确认单值模式跳过语言加载。保留该例外，不增加配置读取 |
| `show missing`、`probe missing -o json`、`ns BAD`、导入不存在的文件、非 TTY 启动 `tui` | 双语诊断随设置切换，均退出 1 | 保留具体原因及 TUI 替代入口提示；命名空间保留输入原值 |
| `use` 编号菜单 EOF；导入确认 | EOF 均取消并退出 2。`y` 两种语言都保存 1 条；`是` 在中文保存 1 条，在英文退出 2、库为空 | 保留别名的语言条件，禁止根据译文自动生成输入词 |
| 损坏配置的 `ls`、`show demo` × JSON、YAML | 4 组各自中英文 stdout 逐字节一致，均退出 0，stderr 为空；`configProblem` 保持英文，合成敏感标记未出现 | 同一条目分别切换语言；比较相同命令和格式，不跨格式比较字节 |

复现条件：临时受管库目录权限 `0700`，语言文件使用独立 HOME 下的 `.config/kswitch/config.json`。首次库权限错误被拒；随后仅改 `KUBENAV_HOME/config.json` 时两次帮助均为中文，该轮对照作废。修正路径后先通过 `ls --help` 确认英文和中文确实不同，再执行机器对照。

### A 批复核：组合失败与终端

| 场景 | 证据与边界 |
| --- | --- |
| 导入选择取消同时关闭来源失败 | 导出副本 `interaction` 临时测试：提供两个候选，`Choose` 返回 `ErrCancelled`，`Close` 返回独立错误。`ImportSelection.add` 返回值只匹配关闭失败，不再匹配取消。`interaction/import.go:54–58` 会覆盖原错误。下文记录 CLI/TUI 对照 |
| 子进程退出与清理失败 | `TestLaunchCleanupPreservesChildFailure` 通过：子进程退出 23 时保留 23 并报告清理失败；退出 0 时返回清理错误 |
| 已提交后刷新失败 | `TestRestoreSuccessVisibleAfterReloadFailure`、`TestProbeReloadDiagnosticKeepsResult`、`TestBatchWriteAndReloadFailureRequiresFreshCatalog` 通过。保留已取得结果及过期提示 |
| 业务失败叠加写错 | 见上表 `probe --all -o json`；`commands/probe/output.go` 先处理编码写错，不能用统一的业务优先规则覆盖 |
| 真实 PTY 与 Shell | `results/batch-20261230T075905Z-bl665djo`：`native-picker`、`tui-shared`、`zsh-sessions-protocol`、`fake-ssh`、`namespace-switch`、`session-failures` 六项通过。`kubenav.plugin.zsh:46–58` 的切换、取消环境变量及选取路径均依赖退出状态；保留条件执行顺序 |
| SSH 终端交接 | `python3 -B tests/ssh_loopback.py` 完整回环专项通过，覆盖真实 OpenSSH 客户端、前台进程组交还、导入刷新和取消清理。服务为隔离回环夹具，未连接外部环境 |

另运行 `go test -count=1` 覆盖 `cli/process`、`commands` 根包、`tui`、`interaction`、`common/locale`、`cli/console`、`cli/selector`、`ui/completion` 八个包，均通过。`TestChineseTUILocalizesWorkflowAndPreservesData` 覆盖中文导航、导入、用户字段及状态筛选；不代表全部弹窗和异步错误已双语验收。

**取消与清理对照**：原版 `TestSSHContextMenuInputHandoff/interrupt` 退出 2，`TestTUISSHCancelDuringContextSelection` 显示取消。另在临时副本保留真实 `Close()`，只在取消且关闭成功后注入合成关闭错误，模拟返回失败。CLI 退出 1、stdout 为空、stderr 出现注入标记，未请求确认、未创建活动库；TUI 显示注入标记而非取消，库仍为空，事件循环可继续。首次注入测试用实际退出码改写了用例分支，误走成功写入断言；修正为独立断言退出 1 和未建库后通过。此实验验证错误优先级，不代表真实 SSH 故障必然产生该内容。

此处只验证了**来源已经打开，在选择 context 时取消，随后关闭失败**。建议保留 CLI 退出 1，TUI 显示失败，安全说明为“已取消操作，关闭来源失败”。单独取消仍为 2。不得因错误链中保留取消原因就改写主状态。

| 阶段 | 保留的判断位置与约束 |
| --- | --- |
| 建连、打开来源 | `importing/ssh_control.go:63–75`、`importing/import.go:211–219` 可能合并清理错误；`interaction.CollectImport` 会先检查 `ctx.Err()`。保持现有顺序，不套用选择阶段的退出 1 |
| 读取、选择、关闭 | `interaction/import.go:54–58` 已验证的选择取消后关闭失败单列；其余读取取消依照原阶段处理。操作入口先确定主结论，保留次要原因，不对聚合链任意命中即改判 |
| CLI 与 TUI | `commands/import/command.go:92–97` 在根入口前转换取消，`tui/task.go:123–130` 在任务层识别取消。两处均须区分已选主结论与次要原因；终端恢复失败沿用原先停止及恢复流程 |

未验证的组合不改变退出语义。D/E 批先补分阶段基线和候选对照；如有差异，保留旧行为或另行评估，无需增加全局状态机。

### A 批复核：82 个诊断调用点

以 `a275770` 的 `internal/` 为根，表内按 `.go` 文件及行号登记，逗号分隔的每个行号计一次。**实测**表示在隔离二进制上触发过相应出口；**映射**表示根据源码指定安全说明，仍需行为测试；**内部**表示不把该错误文本当作公开模板，不能由此推断旧版一定不会显示。已有 `%w` 前缀、格式化后命中的完整译文、启动双语提示均单独处理。若内层错误经其他路径冒出，保留错误身份，由了解操作的上游选择安全提示。

| 源文件:行号 | 出口与处理 | 英文键或语义 → 中文期望 |
| --- | --- | --- |
| `cli/output.go:19` | 实测 `ls -o BAD` 退出 1；其他命令保留原语法拒绝路径 | `unsupported output format %q (choose table, json or yaml)` → 不支持输出格式 %q（请选择 table、json 或 yaml）。 |
| `environment/config.go:66` | 实测 `use` 和 `run` 中英文混排；只附已审查的子原因 | `managed entry is no longer a valid kubeconfig` → 受管条目的 kubeconfig 已失效 |
| `kube/config.go:192` | 实测导入预览显示英文；参数只允许 CA 证书、客户端证书、客户端私钥三个固定标签 | `both a path and inline data are set for %s` → %s 同时设置了路径和内联数据。 |
| `kube/config.go:196` | 实测三个标签均已译，保留原句；禁止打印引用路径或文件内容 | `cannot read referenced %s` → 无法读取引用的%s。标签为 `CA 证书` 时保留现有空格 |
| `activation/effective.go:160` | 映射：生效配置关联校验，保留恢复建议 | `managed entry context does not match the active config; re-import or switch to another entry` → 受管条目的 context 与生效配置不一致，请重新导入或切换到其他条目。 |
| `activation/remove.go:118` | 映射：保留已有前缀，不能报告已删除 | `cannot make default entry durable before deletion` → 删除前无法将默认配置入口同步到磁盘 |
| `backup/archive.go:225` | 映射：归档写入，不能报告成功 | `unexpected file size while writing backup` → 写入备份时文件大小与预期不符。 |
| `backup/archive.go:363` | 映射：恢复校验，保留已有前缀，隐藏未审查的数据库错误 | `invalid SQLite snapshot` → SQLite 快照无效 |
| `cli/process/launch.go:96` | 映射：交互会话成功后清理失败；子进程已失败时另走警告路径 | `Session cleanup failed` → 会话清理失败 |
| `cli/selector/namespace_picker.go:150`、`cli/selector/selector.go:158` | 映射：保留已有前缀，不能误报取消 | `terminal selection failed` → 终端选择失败 |
| `tui/app.go:81` | 映射：屏幕运行失败，`%s` 为入口提供的提示，不能二次翻译；`%w` 仅保留原因 | 沿用已本地化的替代入口提示；未知原因使用 `terminal UI failed` → 终端界面运行失败。 |
| `common/locale/locale.go:37`、`settings/settings.go:35,39,42,46,57,69,74` | 启动：语言尚不可用。实测非法语言、损坏 JSON、非对象、超过 64 KiB；其余按源码核对 | 保留原「中文 / English」顺序、路径和 `%s: %w` 外层关系；只展示安全原因。跳过偏好读取的专用入口不新增读配置副作用 |
| `environment/model/entry.go:78,81,86,91,95,98` | 映射：`storage.scanEntry` 返回 `Validate` 错误；目录读取与恢复入口分别处理 | 分别对应 ID 或摘要无效、缺少 context 或名称、元数据无效、标签无效、探测结果无效、探测时间无效。沿用各自固定英文原因，不显示异常字段值 |
| `importing/plan.go:178`、`protocol/encode.go:33` | 内部：编辑计划索引或动作不符、编码格式不符 | 入口先校验；不得将内部格式集合当成 CLI 支持范围 |
| `importing/ssh.go:145`、`kube/probe.go:80` | 内部：SSH 输出限长标记和探测超时原因 | 复用 `remote file exceeds 16 MiB` 的现有译文、探测状态及失败原因；不显示内部 writer 错误或超时链 |

下表 52 处均在 `internal/storage/`。业务与界面之间沿现有接口传递可判断的原因；不允许 `commands`、`interaction`、`presentation` 或 `i18n` 为翻译错误直接导入 `storage`。同一来源经过修复、机器字段等不同出口时，优先遵循各自公开范围。

| 源文件:行号 | 出口与处理 | 目标说明 |
| --- | --- | --- |
| `lease.go:171` | 实测 `TMPDIR` 含路径列表分隔符，`run` 在启动子进程前失败 | `invalid temporary directory for KUBECONFIG` → KUBECONFIG 临时目录无效。 |
| `store.go:167` | 实测库锁权限 0644，`ls -o json` 已有前缀和具体中文原因 | `invalid lock file` → 锁文件无效；保留普通文件和 0600 权限要求 |
| `transaction.go:355,360` | 实测损坏 JSON 及空对象均拒绝恢复 | `invalid library transaction manifest` → 配置库事务清单无效。 |
| `transaction.go:365` | 实测清单中的文件记录非法 | `invalid library transaction file` → 配置库事务文件记录无效。 |
| `transaction.go:327` | 实测事务标识不匹配，保留清单 | `library transaction does not match the database token` → 配置库事务与数据库中的事务标识不一致。 |
| `transaction.go:241,246` | 映射：提交后无法重开或恢复；存储注入证据见上文 | `library commit outcome could not be recovered` → 无法确认配置库的提交结果。不得宣称已回滚或建议直接重试 |
| `transaction.go:294,384` | 映射：恢复受阻，不能继续覆盖文件 | `invalid library transaction token` → 配置库事务标识无效；`managed config differs from both transaction states` → 受管配置与事务前后的内容均不一致。 |
| `transaction.go:211,220,402` | 映射：暂存、目标冲突、安装失败 | 分别为无法暂存现有配置、目标已有未受管配置文件、无法安装暂存配置。保留英文固定前缀，不附原始系统错误 |
| `transaction.go:75,127,132,143,153` | 映射：变更目标消失、摘要校验或刷新冲突 | 两处 `entry does not exist` 复用「条目不存在」；其余分别为原配置摘要无效、接管摘要与文件不符、刷新期间目录摘要已变。保留操作阶段 |
| `records.go:59,63,67,74,112,118` | 映射：读写校验或旧快照能力限制 | 依次为探测结果无效、标签列表无效、单个标签无效、探测时间无效、探测结果无效、旧版快照无法保留探测结果；不得当作空库 |
| `migration.go:63,70,112` | 映射：旧库完整性、备份前置条件、备份失败 | `invalid library database integrity` → 配置库数据库未通过完整性检查。版本 1、2 已有完整译文；`pre-migration backup %q` → 升级前备份 %q，仅使用允许显示的备份路径 |
| `repair.go:41,68,72,77,91,98` | 内部：`interaction.RepairPreviewError` / `RepairCommitError` 已区分阶段 | 保留预览、无需修复、取消和提交的现有安全模板；禁止穿透到救援路径、原文件或 `%w` 正文 |
| `files.go:20,34`、`lease.go:159,299`、`store.go:66,148` | 内部：读文件参数、会话来源或更新、空根目录、已关闭会话 | 按实际读库或会话操作选择安全回退；不把内部 ID、摘要或生命周期细节直接拼入错误 |
| `migration.go:50`、`restore.go:164`、`schema.go:73`、`snapshot.go:25,67` | 内部：备份格式、恢复暂存状态、快照输入校验 | 在备份或恢复边界报告相应阶段；已有 `invalid SQLite snapshot` 等外层说明优先 |
| `transaction.go:50,56,61,68,71,115,148,195` | 内部：批次、变更组合、摘要约束、事务标识生成校验 | 保留原因和禁止写入的行为；由操作入口报告失败，不公开内部变更结构 |

**补充实测条件**：使用从 `a275770` 构建的二进制、临时 HOME 和两份合成库。对三个证书字段分别构造缺失路径、路径与内联数据共存，共 12 次双语导入，全部退出 1。受管配置损坏时 `use`、`run` 的前缀未译；`show` 仍可返回条目。对锁权限、损坏清单、非法文件记录和标识冲突，`ls -o json` 均退出 1 且 stdout 为空，空对象另用 YAML 验证。受测双流未出现置入的私有标记。只在临时库构造这些数据，未连接集群。

### A 批复核：定向补测

复审补测使用 `v0.6.1`（`a275770`）的独立导出树、Go 1.26.12、临时 HOME 和本机 HTTP 回环服务。[基线测试材料](baseline_test.go.txt) 固定的是**旧版**行为，包含 2 个菜单、5 个外改接管、45 个格式与探测子用例，合计 52 个全部通过。复跑时从仓库根执行，使用独立临时目录；不要把旧版缺陷断言复制成候选版通过条件。

```sh
(
  set -eu
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  git archive v0.6.1 | tar -x -C "$work"
  cp .agents/specs/2026-12-30-0.6.2-io-diagnostics/baseline_test.go.txt "$work/tests/integration/baseline_test.go"
  cd "$work"
  go test ./tests/integration -run '^TestBaseline(Selection|Adoption|Formats)$' -count=1 -v
)
```

本轮每次只对命中位置注入一次故障，其余写入成功。`error` 返回 `io.ErrClosedPipe`；`short` 返回 `(len(p)-1, nil)`，用于防御性测试，违反正常 writer 约定。不能把此结果推断为真实 Shell 管道的普遍行为。真实断管的信号 13 单独记录。

| 情形 | `v0.6.1` 实测结果 |
| --- | --- |
| `use` 标题 `Choose a context` 首次写错或短写 | 后续编号提问仍写出，`1` 加换行被消费，剩余 0 字节，退出 0，默认软链接指向选中条目。持续故障时提问本身失败可拦截输入，不能保护单次菜单失败 |
| 合法外改后 `rm` | `API Server` 预览行单次写错，退出 1，确认剩 2 字节；另一次完整预览后回答 `n`，退出 2。两者目录仍有原 ID，内容与外改一致，摘要已更新为外改摘要 |
| 合法外改后 `use` | 默认入口为普通文件时，先提示接管，再因非软链接退出 1，普通文件内容不变。警告单次写错、切换成功后结果单次写错两组均退出 0，默认软链接已更新。三组摘要均已接管 |
| `ls`、`show ID`、`current`、成功的 `probe --all` × JSON/YAML | 正常和无错误短写均退出 0，stderr 为空。显式写错退出 1，仅有 `kubenav: io: read/write on closed pipe` |
| `probe --all` 单目标认证失败或双目标一成一败 × JSON/YAML | 均退出 1。正常与短写显示 `kubenav: <ID>: probe failed: authentication failed`；显式写错仅报告写入错误，不追加逐目标诊断。所有目标均已有探测历史 |
| 同三种探测结果 × 人读 | 正常、写错、短写的退出状态相同：成功 0；单目标失败 1，`probe failed: authentication failed`；双目标混合 1，`one or more checks did not succeed`。失败提示无机器 ID，均已写历史 |

第一次测试将单目标 `--all` 误判为汇总，三个人读断言失败。核对 `commands/probe/batch.go:17–41` 后按目标数区分，加入双目标对照后复跑。候选机读短写应进入与显式写错相同的路径；人读仍保留业务结论。

**文件级机器字段**：在另一份临时库中，用 `ls --help` 确认切换 `en` / `zh-CN` 生效。对同一条目依次设置权限 0644、写入引用不存在 `tokenFile` 的有效配置、移除受管文件。三种状态下 `ls` 和 `show demo` 的 JSON/YAML 共 12 组双语对照，均退出 0、stderr 为空、同组 stdout 逐字节一致，未输出合成引用标记。`ls` JSON 中 `configProblem` 依次为 `library file must be regular and mode 0600`、空串、`open <受管路径>: no such file or directory`（本机）。只读展示未验证该令牌文件可用性，不能将空串解释为认证成功。缺失文件时旧字段包含本地路径，[原契约](../../../docs/reference/cli/ls.md)也公开 `configPath`。对照材料以占位符记录，禁止把真实路径带入日志或替换协议原值。

### 已有译文的错误身份

158 处命中译表只代表存在对应文本。D/E 批按出口抽样和迁移，不按英文内容匹配错误，不再复制一份 158 行清单。

| 出口 | 身份迁移与验证 |
| --- | --- |
| 导入、配置检查 | `kube/config.go:47,55` 等需保留具体提示的匿名错误，由所属包提供稳定原因，在允许引用该包的边界选取安全模板。相同文本的外部错误不能复用这一身份 |
| 删除及复核 | `activation/remove.go:81,101` 分别表示默认条目受保护、预览后变化，保留阶段差异、拒绝写入和原双语说明 |
| 库文件及权限 | `storage/files.go:78,89` 等由可依赖存储的用例适配为可判断原因；界面不直接导入存储。机器投影单独对照，未知原因由操作入口回退 |

### PATCH 范围

按[版本判定](../../../docs/release.md#版本判定)区分输出组件的失败返回与进程退出。以下为 0.6.2 冻结的实施范围。

| 场景 | 0.6.2 目标行为 | 依据和脚本影响 |
| --- | --- | --- |
| 编号菜单、确认、预览未完整显示 | 停止依赖输入，返回 1，不触发目标提交；保留预读与既有外改接管 | 单次写错也能导致 `use` 误切换。按 [use](../../../docs/reference/cli/use.md) 区分错误与取消。普通 `kn` 仅调用 `use`，不直接导出环境变量 |
| `ns`、`repair` 提交后 stdout 短写 | 与显式写错一致返回 1，保留提交事实，不重试 | [ns](../../../docs/reference/cli/ns.md) 和 [repair](../../../docs/reference/cli/repair.md) 已约定输出失败。脚本须先查询状态，避免重复提交 |
| `path`、`current --get-*` 的不完整写入 | 按既有写失败返回 1，不追加 stdout 数据；正常字节不变 | [path](../../../docs/reference/cli/path.md)、[current](../../../docs/reference/cli/current.md) 要求完整单值；调用方需检查状态，已写出的片段无法撤回 |
| `ls`、`show`、`current`、`probe` 结构化结果 | 受检写入器将短写传给原编码失败路径，返回 1；`probe` 先报告写入失败，保留已保存历史，不再追加目标诊断 | 四命令 JSON/YAML 均已补测。截断不能当成完整数据，不得重发或回退成人读 |
| `ls`、`show`、`current`、`probe` 人读结果、帮助、`current --prompt`、提交后普通通知及非阻断警告 | 内部捕获并停止当次写入，保留旧版对外状态和流向。`probe` 保留目标数对应的业务结论。`use` 接管后的提示失败不擅自中断切换 | 不将全部 0 改为 1。任何扩大失败范围的提案先按 MINOR 评估；提示符保持原脚本行为 |
| 取消、清理、子进程、断管 | 单独取消 2；仅已验证的导入 context 选择取消后关闭失败保留 1，其他阶段保留各自基线。子进程非零原样透传。stderr 失败不递归；不全局改信号处理 | 以组合失败与真实管道证据为准。`__complete`、`__kn_env`、元数据、Schema 继续走专用路径，未证实的改变不纳入 |
| 文案及错误迁移 | 修复上述可复现漏译，保留具体的既有安全说明；不翻译机器字段、不改变查询和写入结果 | `configProblem`、中文输入别名、语言加载例外分别对照。内部错误没有稳定映射时不得直接公开 |

`kubenav.plugin.zsh:46–69` 分支分别验证：普通 `kn` 调用 `use`；帮助在 `use --help` 成功后追加快捷帮助；`--unset` 依赖 `__kn_env unset` 成功；`-e` 仅在 `__kn_env select` 成功且路径校验通过后导出 `KUBECONFIG`。禁止把普通切换的通知状态当作 `-e` 的导出条件。

**实施约束**：上表涉及退出状态的修复依据已通过专项复核。若候选对照暴露新的兼容性差异，暂停相关项并按冻结记录处理。实施时先将拟修复路径转为仓库回归测试。

## 分批改造计划

批次表示依赖顺序，K 编号保持稳定。A、B 批已完成。经授权并行实施 C–H，按依赖关系集成：先落地领域错误身份，再接入 CLI 与 TUI 并切换语言包。I 批以候选版本证据为准。

| 批次 | 范围及先后关系 | 最小验证与退出条件 |
| --- | --- | --- |
| A · 基线 | K01–K14。清点各入口、公开诊断及双语交互场景，核定失败语义与 PATCH 范围 | 用 `v0.6.1` 二进制记录双流、退出码和断管，用同版源码注入短写。按[冻结条件](#冻结条件)逐项复核，未决行为不得带入实施 |
| B · 边界 | K09、K10、K14。核对两个新包、语言包迁移及展示组件的依赖方向 | `tests/test_quality.py` 加入正反例，阻止领域依赖界面、反向依赖和 `errs` 与语言包互引。迁包时同步切换门禁路径 |
| C · 输出 | K01–K03。先用 `ls` 贯通人读与机器分派，再迁移 `show`、`current`、`probe`，最后处理帮助、菜单、预览及其余人读路径。逐项登记协议例外 | 四命令格式矩阵与替代 Printer 测试；复用 `TestPreviewStopsAtFirstWriteFailure`、`TestWriteRequiresCompletePreview`、`TestRepairRequiresCompletePreview`，补短写、确认输入余量及提交后通知失败 |
| D · 错误机制 | K04、K05。先迁移修复包装，验证已译错误的身份和两端共享规则，再迁移根出口和有序诊断。仅有重复规则时提取 `presentation.ErrorText` | 对比原始原因、用户可见文本、退出状态；复用 `TestRootPreservesConfirmationCancellation`、`TestProbeMachineDiagnosticLines` |
| E · 安全呈现 | K04、K05、K09。迁移探测行、导入来源问题、详情、TUI 任务及批量操作 | `TestMachineBatchSeparatesResultsAndDiagnostics`、`TestCLIProbeHumanDiagnosticsOmitPrivateErrors`，补未知原因、伪造同文错误与合成敏感参数反例 |
| F · 动态错误 | K06。迁移命名空间两类校验和所有消费入口，再移除旧解析 | `TestNamespaceInvalidNameLocalized` 与领域类型断言，核对模板参数、嵌套错误、英文回退及无效输入后状态 |
| G · 国际化 | K07、K08、K11–K14。D–F 先迁出错误职责；随后单独迁包。基线直接引用含 41 个生产文件和 76 个测试文件，迁移前重新清点 | 同步 `.agents/skills/architecture-review/scripts/check_boundaries.py`、该 Skill 的 `SKILL.md`、`tests/test_quality.py` 正反例及包路径文档。验证新包允许和禁止依赖，再分组迁移文案、移除 `Bilingual`，不保留旧包别名 |
| H · 长期规则 | K10、K14。汇总静态检查、行为测试、必要例外和文档 | 验证规则既能抓住反例，也允许原始协议和合法动态数据。同步 `AGENTS.md`、架构、编码、设计、测试规范及受影响模块契约与索引 |
| I · 整版验收 | K01–K14。核对同一候选 SHA 的跨版本证据、整版范围和未决项 | 对照 `v0.6.1`，逐项关联证据；P0/P1 清零后才进入发布预检 |

## 执行与发布边界

2026-12-30 执行调整：用户指定完整检查交给 GitHub Actions。开发时保留定向回归、架构评审、暂存范围及文档核对；以草稿 PR 对应的 `CI` 工作流核查完整检查、安全扫描、平台、竞态、端到端和覆盖率。未执行或失败项不计通过。草稿 PR 不授权合并和发布。

跨版本对照：在仓库根运行 `python3 .agents/specs/2026-12-30-0.6.2-io-diagnostics/compare_cli.py`；可加 `--candidate PATH` 核对指定二进制。脚本独立导出 `v0.6.1`，使用临时 HOME、回环端口和合成配置。`--self-test` 只用于验证夹具。

每批遵循 TDD：固定旧行为或写失败反例，确认能捕获目标差异，再实施最小变更。保留原有断言强度，按[编码规则](../../../docs/coding-rules.md)同步已生效契约。定向测试、`make check`、`make test` 和文档检查通过后按授权本地提交，再独立评审。跨包职责变更在提交前完成架构复核。对照失败时暂停本批，定位差异；需要回退时将实现、调用方、测试与门禁作为一组处理，不以长期双路径避开失败。

证据按“验收编号、基线与候选 SHA、场景、语言和终端条件、注入失败点、预期与实测双流、退出码、输入余量、持久化状态、测试名或批次、评审结论”记录。对不涉及输入或持久化的用例注明不适用。仅用临时 HOME、模拟依赖和合成配置。

按本方案新增两个生产包并调整跨包职责，已触发[架构专项治理](../../../docs/release.md#架构治理门禁)。I 批须复核 `v0.6.1` 至候选 SHA 的全部差异，完成专项治理与高风险严格检查，包括安全与平台验证。

整版执行 `COVERAGE_BASE=v0.6.1 make verify`。分别记录 K01–K14、历史 13 条验收、原有 15 个 E2E 场景、Race、性能及覆盖率差异。另用 `v0.6.1` 对照输出、交互、双向备份和隔离会话，不能用历史 E2E 基线替代。基线综合 93.44%、Go 91.88%、E2E 74.63%；E2E 目标 75%，变更块 95% 为本版自定目标。说明回退和不可比项。

不新增命令、语言、存储或机器协议字段，不调整探测判定。涉及兼容性争议时先暂停相关批次，保留对照证据；按[发布策略](../../../docs/release.md#发布策略)决定缩减范围或移入后续版本。
