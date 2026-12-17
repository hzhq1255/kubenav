# CLI 机器输出：0.4.0 核心与 0.5.0 候选

2026-12-17 · [路线图阶段 3](../../../docs/roadmap.md) · 0.4.0 仅交付 F07 `show`、F08 `current`，保持 `ls` 兼容。`probe` 机器输出和 `--schema` 后移至 0.5.0 候选，保留设计及验收条件。

## 已定范围

- `ls` 和 `show` 完全共享受管条目模型。`ls -o json/yaml` 返回数组，`show -o json/yaml` 返回与数组元素相同的单个对象，不额外包装。
- `current -o json/yaml` 使用独立的生效环境模型。一次查询报告当前进程实际使用的环境，区分全局默认、会话副本及外部配置。保留 `--prompt` 和现有 `--get-*` 的字节语义。
- 后续 `probe` 结构化输出覆盖当前配置、指定名称或 ID、`--all` 三种探测范围。复用[现有探测规则](../../../docs/reference/cli/probe.md)，不改变超时、认证安全边界、历史写入和退出码。
- KubeNav 保持命令式 CLI。`--schema` 仅描述所在命令的结构化输出，供脚本、AI Agent 和契约测试使用。不引入 `explain` 子命令或声明式资源模型，也不要求纯文本命令提供 Schema。
- `-o json/yaml` 仅输出数据，不嵌入字段说明。`--schema` 独立输出标准 JSON Schema，`description` 固定使用英文，解释字段含义、来源和容易误读的边界。Schema 不随界面语言变化；中文解释放在本地化帮助和契约文档中。
- 机器模式下参数校验或查询失败时，非零退出，stdout 为空，stderr 沿用普通文本诊断。脚本依据退出状态判断成败，不解析错误文案。0.4.0 不引入结构化错误或额外的业务错误码。
- Skill 说明如何选择命令和解读结果，先引用契约页，待 `--schema` 发布后再引用该入口，不重复维护完整字段表。

## 人读界面边界

所有人读输出（含帮助、选择器、警告和机器模式下的文本错误）遵循[终端界面设计规范](../../../docs/design.md)，复用现有组件。机器字段不决定人读布局。`show` 沿用[条目详情](../../../docs/reference/cli/show.md)，`current` 沿用[生效环境详情](../../../docs/reference/cli/current.md)：以实际生效的 context 为标题，保留范围与状态、Kubernetes 引用、来源及历史探测信息。新增会话信息纳入现有分组，明确区分实际生效、全局默认与来源。

## `show` 目标选择

人读模式保留模糊搜索和选择器，无参数或重名时交互选择。`show -o json/yaml` 必须提供稳定 ID 或唯一精确名称，不读取交互输入。缺少目标、重名、无匹配或仅有模糊匹配时均报错，即使模糊候选只有一个也不自动选取。

条目可读取但受管配置损坏时，查询仍成功，返回条目对象并用 `configProblem` 说明问题。无法读取条目本身则按查询失败处理。

## `current` 分层模型（方案 B）

`current -o json/yaml` 成功时返回一个对象，以下五个顶层字段始终存在：

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `scope` | string | `global` 全局默认、`session` 独立会话、`run` 单次执行、`environment` 外部设置的 `KUBECONFIG` |
| `entry` | object 或 null | 实际生效配置关联的受管条目，仅含 `id` 和 `name`。不能唯一关联时为 `null`，不另设 `managed` |
| `globalDefault` | object 或 null | 全局默认关联的受管条目，仅含 `id` 和 `name`。未设置或指向库外时为 `null`。与 `ls`、`show` 中判断单条记录是否为全局默认的布尔字段含义不同 |
| `effective` | object | 从实际生效配置读取 `context`、`cluster`、`user`、`namespace`、`server`（字符串）和 `namespaceImplicit`（布尔值），不以来源条目覆盖临时修改 |
| `configPaths` | string[] | 按加载优先级列出生效配置路径。单路径也使用数组，会话中列出实际副本路径 |

作用域和受管归属独立判断。例如手动设置 `KUBECONFIG` 指向受管文件时，`scope` 为 `environment`，`entry` 仍可非空。分组、标签、描述、依赖和历史探测由 `show` 提供，不加入 `current` 机器模型。

## `probe` 实时结果（0.5.0 候选）

`probe -o json/yaml` 有结果时统一返回数组（方案 B）。探测当前配置或指定单个目标时返回单元素数组；`--all` 即使只有一个结果也使用相同结构。

每个结果必须包含布尔字段 `success`，表示该目标按现有探测规则是否通过。`status` 表示服务状态，`identity.status` 表示身份检查结果，另列 Kubernetes 版本及接口尝试链。服务可用时，身份检查返回 `401` 则 `success` 为 `false`，身份接口不可用仅为提示，`success` 仍为 `true`。

实时探测的状态枚举使用小驼峰（lowerCamelCase），例如 `available`、`authenticationFailed`、`permissionDenied`、`tlsError`、`networkUnavailable`、`timeout`。`ls` 和 `show` 的历史状态沿用原有取值。

区分“未能发起探测”和“探测得出失败结论”。前者无结果时 stdout 为空，后者保留已完成的结构化结果，诊断写入 stderr。`--all` 部分失败时仍输出所有已完成的结果，退出码为 `1`。

## 字段说明入口（0.5.0 候选）

`ls`、`show`、`current`、`probe` 的 `--schema` 统一输出 JSON 格式的 JSON Schema Draft 2020-12。输出契约随 KubeNav 版本发布，不另设版本号。字段名和新增状态枚举使用小驼峰，`description` 固定为英文。

`--schema` 独立运行，不交互、不读取配置库、不访问网络。与 `-o` / `--output`、查询目标或筛选条件（含 `probe --all`）同时使用时按参数错误处理。

| 命令 | 描述的输出 |
| --- | --- |
| `kubenav ls --schema` | 受管条目数组，元素定义与 `show` 共用 |
| `kubenav show --schema` | 单个受管条目，无需提供名称或 ID |
| `kubenav current --schema` | 当前进程的生效环境 |
| `kubenav probe --schema` | 实时探测结果数组，三种探测范围共用同一元素定义；不访问 API Server 或写入历史 |

字段说明应明确类型、必填性、枚举及空值规则。例如 `ls` 和 `show` 的 `globalDefault` 表示全局软链是否指向该条目，不代表当前会话选择；`probe.status` 描述上次探测结果，不代表实时连通性。

## 待定设计

- `probe` 其余字段、各状态字段的完整枚举及空值规则。

## 0.4.0 验收要点

`d310eae` 后整改：`zsh-sessions-protocol` 核对 global、run、同源 session 和外部多路径 environment，`entry`、`globalDefault`、临时 namespace 和路径顺序；`TestIsolatedRunAndMachineResults` 核对 `ls` JSON 与 `show` YAML。`current` 的两种引用在一次全局锁和库锁中生成。历史传输协议仍由独立的 v0.3.1 二进制对照。

- [ ] 对改动的人读界面按设计规范补布局测试：60/80/120 列、中英文、CJK 与组合字符、空值、长 ID 和路径、非 TTY、`NO_COLOR`、`TERM=dumb`。机器输出独立验证，不受终端样式和宽度影响。
- [ ] 同一受管条目的 `ls` 与 `show` 共享字段一致；JSON 与 YAML 解码后语义等价，不含凭据正文或展示文案。
- [ ] 验证 `show` 人读模式仍可交互；机器模式下精确名称和稳定 ID 成功，缺少目标、重名、无匹配和唯一模糊匹配均不弹菜单、不读 stdin。配置损坏但条目可读时退出码为 0，`configProblem` 非空。
- [ ] 分别捕获退出状态、stdout 和 stderr，验证参数错误及查询失败时无数据输出，错误仅以普通文本写入 stderr。
- [ ] 用合成库覆盖 `current` 四种作用域，核对 `entry` 和 `globalDefault` 不同或分别为 `null`、临时 namespace 和多路径优先级。查询不触发网络访问；人读详情保留历史探测，机器输出不混入历史状态。
- [ ] 对照 `v0.3.1` 验证既有机器协议，核对帮助、契约页、示例及 Skill 的字段解释。

## 0.5.0 候选验收要点

- [ ] 核对 `probe` 每项的 `success` 为布尔值，服务与身份状态枚举符合小驼峰约定。覆盖服务可用但身份检查返回 `401`、身份接口不可用两种判定，以及批量结果中成功与失败并存的情况。
- [ ] 四个 `--schema` 入口在库不可读时均可独立输出，不访问配置库或网络；与 `-o` 或 `--output` 同用时返回参数错误。验证 `show dev --schema`、`ls --schema --group a`、`probe --schema --all` 均被拒绝。按 Draft 2020-12 校验 Schema 本身，再用对应命令的实际 JSON 和解码后的 YAML 验证字段类型、必填性和空值。
- [ ] 逐个对照中英文界面下 `ls`、`show`、`current`、`probe` 的 `--schema` 输出，确认字节一致且字段说明为英文；核对中文帮助和契约页对关键字段的解释。
- [ ] 用模拟 API 覆盖 `probe` 三种范围、超时、身份接口不可用、身份 `401` 和 `--all` 部分失败。验证单目标成功或探测失败均返回单元素数组，`--all` 返回所有已完成结果的数组；对照人读模式的判定、退出码和历史写入，确认 `probe --schema` 不发请求。
