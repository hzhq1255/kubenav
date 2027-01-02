# `kubenav ls`

> 核对基准：2027-01-01 / 0.7.1 本地候选

读取受管目录并输出名称优先的列表，支持模糊搜索、按元数据或 kubeconfig 引用筛选，以及 JSON/YAML 机器输出。命令不访问集群，也不在列表中显示完整 ID、context 或用户引用。

`internal/commands/ls/command.go` 声明筛选选项，解析重复标签并调用目录查询。空库提示与人读列表使用 [CLI 共用排版](../modules/cli-view.md)。同包 `layout.go` 负责列宽、状态词、全局默认标记和续行，布局测试见 `layout_test.go`。机器分支由 [protocol.Entries](../modules/protocol.md) 投影，交给 [output.Machine](../modules/cli-output.md) 写出。

## 语法

```sh
kubenav ls [QUERY]
kubenav ls --group GROUP [QUERY]
kubenav ls --tag TAG [--tag TAG]... [QUERY]
kubenav ls --namespace NAMESPACE [QUERY]
kubenav ls --context CONTEXT [QUERY]
kubenav ls --status STATUS [QUERY]
kubenav ls -o json|yaml [QUERY]
kubenav ls --schema
```

以上条件可以组合使用，例如：

```sh
kubenav ls --group platform --tag prod --namespace team
kubenav ls -o json --status available
```

## 选项

[`ls --schema`](help.md#离线-schema) 离线描述条目数组，元素与 `show` 共用定义。单独使用，不接受查询、筛选或输出选项。空列表是 `[]`，未探测的 `probe.time` 是空字符串。

| 选项 | 默认 | 说明 |
| --- | --- | --- |
| `--group` | 空 | 按分组精确筛选，忽略大小写 |
| `--tag` | 空 | 按标签精确筛选，忽略大小写；可重复，逗号分隔的值按 AND 处理 |
| `--namespace` | 空 | 按生效命名空间精确筛选，忽略大小写；未显式设置时按 `default` 匹配 |
| `--context` | 空 | 按 context 精确筛选，忽略大小写 |
| `--status` | 空 | 按配置问题或历史服务状态精确筛选，忽略大小写，不按可用性筛选 |
| `-o`、`--output` | `table` | 输出格式：`table`、`json` 或 `yaml`，不区分大小写 |

`kubenav ls --group 华东 dev` 与 `kubenav ls dev --group 华东` 等价。要搜索字面选项写 `kubenav ls -- --group`。

## 行为

- 读取目录并按名称排序，忽略大小写；全程不探测、不改写条目，也不访问 API Server。
- `QUERY` 按空白拆成多个词，每个词都必须按顺序模糊命中条目的 ID、名称、分组或标签（忽略大小写）。多词之间是 AND 关系。
- `--group`、`--tag`、`--namespace`、`--context` 和 `--status` 都是精确匹配；`--tag` 可重复，所有标签必须同时存在。所有筛选条件与 `QUERY` 之间也是 AND 关系。
- 筛选和机器字段 `status` 以「配置无效」优先；其余使用历史服务状态，从未探测时为「未探测」。服务正常但认证失败的条目仍匹配 `--status available`。
- `--status` 接受存储状态的英文值（如 `available`、`authentication failed`、`not probed`）；中文界面下也接受对应中文标签（如 `可用`、`认证失败`、`未探测`），旧值 `服务可用` 仍等同于 `available`。未知值不会报错，只会得到零匹配。
- 配置库为空时，人读输出提示并建议 `kubenav import`，不输出表头；`-o json|yaml` 输出空数组。
- 有数据但没有匹配时，人读输出只给零匹配提示；`-o json|yaml` 输出空数组，不混入提示文字。

## 输出（人读）

全局默认在名称前标 `*`。正常列表在最后一项结束，图例和探测说明见 `kubenav ls --help`。同一次列表使用同一时刻计算可用性，不发请求，不删除过期历史：

1. 配置损坏或引用不一致，显示「配置无效」，不因旧探测成功而改回可用。
2. 当前整体结论为失败时保留具体原因：服务正常但身份认证失败显示「认证失败」，服务返回权限不足时显示「权限不足」，其余按已保存的服务状态显示；缺少可用原因时显示「不可用」。
3. 文件摘要与目录记录不符、缺少整体结论或时间、时间在未来、距上次探测已满 24 小时，当前结论为未知。存在上次探测记录时显示「上次：…」：已知上次整体失败且服务状态为 `available` 时按上次认证失败显示「上次：认证失败」（红色）；整体结论未知的旧库记录沿用历史服务状态（如「上次：可用」）；其余按上次具体状态着色，如「上次：权限不足」（黄色）。从未探测或没有历史时显示「未知」，保持中性。列表不会接管外部修改，历史不当作当前可用。
4. 其余按最近一次探测的整体结论显示「可用」。

Kubernetes 版本来自上次探测，不着色，也不表示当前可用。仅在版本列有值和空值混排时用 `—` 表示缺值。API 地址只展示协议、主机和端口，不展示路径。查看 context、用户和描述用 [`show`](show.md)。需要重新检查用 [`probe`](probe.md)。

有尺寸的非 `dumb` 终端在空间允许时显示 `◆ KubeNav /` 标题前缀。超过 120 列时优先用富余空间展示完整名称，再加宽列间距。禁色保留布局，管道沿用原有标题。列按终端宽度降级：

| 宽度 | 列与布局 |
| --- | --- |
| `≥112` | 优先同排名称、命名空间、可用性和 API 地址。按各列宽度上限计算能否同排：分组最多 18 格，标签和版本各最多 28 格，超长值在同排时尾截。地址按最多 24 格预留，余量可扩展。仍放不下时把分组、标签和版本移到续行，能同时容纳时共用一条。三列各自全空时省略；同排时版本混合存在则对缺值显示 `—`。 |
| `72–111` | 名称、命名空间、可用性同排。非空分组、标签缩进续行；有版本时显示版本，再显示 API 地址。 |
| `<72` | 名称、可用性同排，命名空间移到第一条缩进续行，其余顺序与中屏相同。 |

普通终端中，分组和标签能与版本、地址完整同排时合并为一条续行。超宽报表的列间距最多六格，剩余空间留在表外。

- 普通交互终端中，两个不同名称从末尾省略后相同时，改从中间省略。仍然相同或原本重名时，补上本次结果中的 `#序号`，编号计入列宽。筛选后序号可能变化。
- 过长的 API 地址从中间省略，其余长值通常从末尾省略；窄屏上版本和地址放不下时分行显示。逐行省略空版本，不为全空版本保留列或续行。API 地址列至少保留协议和完整端口；同排时允许地址中截，名称和其他列优先完整；无版本且信息能容纳时地址完整显示。可用性短词在常用宽度内不截断。
- 输出流不是 TTY、宽度未知时按 80 列布局；不发送 ANSI、清屏或光标控制。只有 stdout 是 TTY、未设置 `NO_COLOR` 且 `TERM` 不是 `dumb` 时才加语义色。
- `NO_COLOR`（包括空值）不改变字段和布局；`TERM=dumb` 保留字段，省去品牌前缀和额外列距，分隔线改用 `-`，占位和截断改用 ASCII 形式。
- `table` 输出不包含完整 ID、context、用户引用或配置文件路径；机器输出会包含这些字段。

## 输出（机器）

`-o json` 输出一个按名称排序的 JSON 数组，`-o yaml` 输出等价序列。字段名固定为 camelCase，空标签和空依赖输出 `[]`，不输出空值占位符、颜色或提示文字。示例：

```json
[
  {
    "id": "0123456789abcdef0123456789abcdef",
    "name": "prod",
    "context": "prod",
    "group": "platform",
    "tags": ["prod", "core"],
    "description": "",
    "server": "https://prod.example.invalid:6443",
    "cluster": "prod",
    "user": "ops",
    "namespace": "team",
    "namespaceImplicit": false,
    "globalDefault": true,
    "status": "available",
    "configProblem": "",
    "configPath": "/home/me/.config/kswitch/configs/0123456789abcdef0123456789abcdef.yaml",
    "source": {
      "kind": "file",
      "locator": "/home/me/prod.yaml",
      "path": ""
    },
    "probe": {
      "status": "available",
      "version": "v1.35.0",
      "time": "2026-12-15T07:20:00Z"
    },
    "dependencies": []
  }
]
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 稳定条目 ID |
| `name` | string | 显示名称 |
| `context` | string | 受管 kubeconfig 中的 context |
| `group` | string | 分组，未设置为空串 |
| `tags` | string[] | 标签，保持录入顺序 |
| `description` | string | 描述，未设置为空串 |
| `server` | string | API Server 地址 |
| `cluster` | string | 集群引用 |
| `user` | string | 用户引用，未配置为空串 |
| `namespace` | string | 生效命名空间；未显式设置时为 `default`，配置不可读时可为空串 |
| `namespaceImplicit` | boolean | `true` 表示命名空间来自未设置时的默认值 |
| `globalDefault` | boolean | `true` 表示全局软链指向该条目；不代表当前 shell 的 `KUBECONFIG` |
| `status` | string | 生效状态（英文规范值）；配置无效时为 `invalid config` |
| `configProblem` | string | 配置问题原文，正常时为空串 |
| `configPath` | string | 受管 YAML 的本地路径 |
| `source.kind` | string | 导入来源类型，如 `file` 或 `ssh` |
| `source.locator` | string | 来源位置；本地文件路径或 SSH 主机 |
| `source.path` | string | SSH 远端路径；本地来源为空串 |
| `probe.status` | string | 上次持久化的探测状态，从未探测为空串 |
| `probe.version` | string | 上次探测到的 Kubernetes 版本，未知为空串 |
| `probe.time` | string | 上次探测时间，UTC RFC3339Nano；从未探测为空串 |
| `dependencies` | string[] | 外部认证程序、证书文件或代理等依赖，未发现时为 `[]` |

- `status`、`probe.status` 和依赖值保持存储层的英文规范值，不随界面语言翻译。
- `configProblem` 是错误原文；需要稳定判断时优先使用 `status`。
- JSON 和 YAML 的条目顺序与 `table` 一致，均按名称排序；字段顺序不构成契约。
- 机器输出包含 `configPath`、完整 ID、context 和用户引用；不要把输出直接暴露到不受信任的日志或外部服务。

## 退出码

JSON/YAML 写入失败或短写时退出 `1`，丢弃不完整结果。人读列表写入失败时停止输出，保留查询状态。

| 情况 | 退出码 |
| --- | --- |
| 输出成功，包括空库和零匹配 | `0` |
| 参数错误（包括不支持的 `--output`）、读取目录或设置失败 | `1` |
| 交互取消 | 不适用；`ls` 不读取交互输入 |

## 副作用与错误边界

- 只读命令：不创建、修改或删除条目、受管 YAML、全局软链或探测历史。
- 读取目录时持有库锁并在一个读事务内完成；不会因为列表操作本身写入目录。
- 与其他命令一样，首次运行会按全局启动流程创建设置文件和库锁（默认语言 `zh-CN`）；这不属于列表结果，也不代表库中已有条目。
- 目录损坏、库格式不受支持或设置 JSON 无效时返回错误，退出码 `1`；不会用空数组掩盖读取失败。

## 机器协议

`-o json` 和 `-o yaml` 是稳定机器输出：顶层是数组，字段名、类型和空值规则按上表；新增字段属于兼容变更。`table` 输出、提示文案和颜色不是稳定解析格式。需要成对的 ID 和显示名称且不读取完整字段时，仍可使用 `__complete`；需要实际生效环境的字段时使用 [`current`](current.md) 的 `--get-*`。

## 相关文档

- [界面设计：列表与响应式布局](../../design.md)
- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [`show`](show.md)（单条完整详情）
- [`probe`](probe.md)（状态取值与探测历史）
- [`current`](current.md)（实际生效环境）
