# `kubenav current`

> 核对基准：2027-01-01 / 0.7.1 本地候选

普通交互终端用编号标题区分生效范围、集群连接和配置来源。小于 112 列时先列配置来源，让生效环境和命名空间留在最后一屏。各档宽度均保留来源路径中的空格；`NO_COLOR` 保留标题与分隔线。管道和 `TERM=dumb` 不加分区装饰。

普通交互终端的详情标题先列受管名称（库外取 context）和生效入口。独立会话、单次命令、环境变量覆盖或实际条目与全局不同时，如能识别全局默认，标题同时列出其名称。即使同名也须核对下方 ID 和实际命名空间。管道及机器输出不增加该摘要。

`internal/commands/current/command.go` 解析选项，同包 `output.go` 通过 `Effective` 读取提示符和单字段，通过 `Current` 读取人读详情和 JSON/YAML 所需的完整结果。命令使用 [CLI 共用排版](../modules/cli-view.md) 展示详情。测得宽度小于 112 列时，先按加载顺序列出来源路径，匹配到路径的引用改用对应的来源标签。

显示当前进程实际生效的 kubeconfig 环境：可能是受管条目，也可能是库外文件或多文件合并结果。无选项时输出键值详情；`--prompt` 和 `--get-*` 是独立的机器输出模式。

## 语法

```sh
kubenav current
kubenav current -o json
kubenav current --schema
kubenav current --prompt
kubenav current --get-config-name
kubenav current --get-context
kubenav current --get-user
kubenav current --get-cluster
kubenav current --get-namespace
```

## 选项

| 选项 | 说明 |
| --- | --- |
| [`--schema`](help.md#离线-schema) | 离线描述生效环境，不读取实际配置。`entry`、`globalDefault` 必须存在，但可分别为 `null` |
| `--prompt` | 依次输出显示名称、context、命名空间三行 |
| `--get-config-name` | 只输出生效配置的显示名称 |
| `--get-context` | 只输出生效 context 名称 |
| `--get-user` | 只输出 kubeconfig 用户引用名；没有时输出空行 |
| `--get-cluster` | 只输出 kubeconfig 集群引用名 |
| `--get-namespace` | 只输出生效命名空间；未设置时为 `default` |

机器模式必须单独使用，不能组合，也不能附加其他参数。`current --help` 显示帮助。

`-o` / `--output` 支持 `json` 和 `yaml`。成功时输出一个对象：

| 字段 | 含义 |
| --- | --- |
| `scope` | `global` 默认入口、`environment` 显式环境、`session` 独立会话、`run` 单次执行 |
| `entry`、`globalDefault` | 分别表示生效配置与全局默认关联的 `{id,name}`，无法关联时各自为 `null` |
| `effective` | 实际配置的 `context`、`cluster`、`user`、`namespace`、`namespaceImplicit`、`server` |
| `configPaths` | 按加载优先级排列的路径数组 |

删除来源后，副本仍可读取，`entry` 为 `null`。手动指定受管路径仍属于 `environment`。读取失败时 stdout 为空。

## 行为

- 优先读取调用进程的 `KUBECONFIG`，按 Kubernetes 客户端规则处理多路径和优先级；环境变量未设置或为空时才使用全局默认 `~/.kube/config`。
- 实际生效配置可能在库外。能成功读取配置，不等于它通过了受管条目的摘要校验。
- 能识别为受管条目，且受管 YAML 的 context 仍与目录记录一致时，显示受管条目的名称和 ID；否则按库外配置显示。
- `entry`、`globalDefault` 和实际生效配置在同一次全局锁范围内读取；涉及受管路径时共用库锁。副本原地合法编辑后仍显示原作用域和来源，`effective` 反映实际内容。
- `--prompt`、`--get-*` 和当前配置探测只需要实际配置。显式指定纯库外配置时，不因全局默认指向旧库而打开或升级它。完整详情和结构化查询需要全局关联，库不可读时报告错误。
- 不探测服务，不访问 API Server，也不运行 kubeconfig 中的 `exec` 或 `auth-provider`；人读详情中的「上次探测」只读取已保存历史。

## 输出（人读）

普通交互终端用配置来源编号代替 context、集群和用户引用中完全相同的路径，未匹配的来源保留原路径。窄终端先按加载顺序列出完整配置路径，折行时保留路径中的空格，再显示作用域和生效引用。宽屏仍先显示作用域。重定向和机器输出不变。

未设置 `KUBECONFIG` 且默认配置加载失败时，人读详情在交互终端保留缺失、不可读或格式无效的说明，并提示刚导入的用户用 `kubenav use` 选择环境。

输出到 stdout，标题是实际生效的 context 名称，随后按三组展示：

1. **范围与状态**：`范围` 为「库外配置」或「受管条目」+ `ID`；`生效入口` 区分全局默认、`KUBECONFIG`、独立会话和单次命令；`全局默认` 显示默认条目 ID、「库外或未设置」或「与实际生效条目相同」。受管条目显示 `上次探测`（无记录时为「未探测」），有版本和时间时一并显示。历史状态不代表当前可用。
2. **Kubernetes 引用**：`上下文`、`用户引用`、`集群引用`、`命名空间`、`API 地址`。
3. **来源**：按优先级列出 `配置来源（优先级 N）`，再给出 `生效上下文来源`、`集群来源`，有用户引用时给出 `用户引用来源`。

- 「受管条目」「全局默认」「实际生效」「来源 current-context」是不同概念；本页不会用同一个标签混用它们。
- 命名空间未设置时显示 `default`；空的可选字段显示 `—`。
- 来源路径和 API 地址保留完整值；超宽时折行，不截断。
- `≥112` 列使用对齐的标签和值；`72–111` 列标签与值同排，长值换行；`<72` 列标签仍在值前，必要时标签单独成行。
- 输出流不是 TTY 时按 80 列折行参考，保留可复制值；只有 stdout 是 TTY、未设置 `NO_COLOR` 且 `TERM` 不是 `dumb` 时才加语义色。
- 不输出 kubeconfig 正文、token、私钥或未经确认已脱敏的下游错误。

## 退出码

| 情况 | 退出码 |
| --- | --- |
| 成功输出详情或机器字段 | `0` |
| 参数错误、配置缺失/不可读/无效、读取失败 | `1` |
| 交互取消 | 不适用；本命令不读取交互输入 |

## 副作用与错误边界

- 只读：不写受管 YAML、不切换全局默认、不修改 `KUBECONFIG`、不保存探测结果。
- 读取期间持有全局锁 `~/.kswitch-default.guard`；受管路径另持库锁。锁文件会保留，供后续进程复用同一 inode。
- 首次运行会按全局启动流程创建设置文件和库锁（默认语言 `zh-CN`）；不会创建条目或数据库。
- `KUBECONFIG` 指向缺失或无效文件时直接失败，stdout 为空；不会退回全局默认掩盖错误。
- 库外配置、合并多文件配置和受管条目使用同一套读取规则；只有 context 与目录记录一致时才显示为受管条目。

## 机器协议

以下输出冻结在传输层，不套列表、详情、宽度、颜色或本地化样式；`NO_COLOR` 和非 TTY 都不改变字节：

- `current --prompt`：三行，依次为显示名称、context、命名空间，每行以换行结束，没有额外空行。显示名称在受管条目时取条目名称，否则取 context。命名空间未设置时输出 `default`；要判断是否显式指定，查看结构化输出的 `effective.namespaceImplicit`。
- `current --get-config-name`、`--get-context`、`--get-user`、`--get-cluster`、`--get-namespace`：各输出一行加换行。`--get-user` 没有用户引用时是空行；`--get-namespace` 未设置时输出 `default`。
- 输出值经过终端安全净化：控制字符和格式字符替换为 `�`，字段顺序、换行和空值语义不变。
- 读取失败时 stdout 为空，错误写入 stderr，退出码 `1`。`--get-*` 和 JSON/YAML 写入失败或短写时也退出 `1`，stdout 可能已写出片段，不能使用。`--prompt` 和人读详情写入失败时停止输出，保留原查询状态。
- 补全与帮助协议见[帮助](help.md)。

## 相关文档

- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [兼容契约：zsh 与 CLI](../../architecture.md#兼容契约)
- [`use`](use.md)（全局与会话切换）
- [`ns`](ns.md)（命名空间写入）
