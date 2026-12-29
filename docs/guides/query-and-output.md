# 查询、筛选与机器输出

> 核对基准：2026-12-29 / 0.6.0 全屏目录重读

场景：库里有多个集群，你想按标签、命名空间或 context 缩小范围，再把结果交给 `jq`/`yq` 或脚本消费。`kubenav ls` 负责这两件事：人读列表和稳定机器输出。

## 为什么筛选「可用」仍有「认证失败」？

`kubenav ls --status available` 筛选的是历史服务状态。假如版本请求成功、身份检查返回 `401`，条目仍匹配这个筛选条件。保存结果后，配置未变时列表在 24 小时内显示「认证失败」，满 24 小时后显示「上次：认证失败」。运行 `kubenav show ID` 核对配置和上次服务记录，需要最新结论时再运行 `kubenav probe ID`。

## 实时检查

用 `kubenav probe --all -o json` 获取已完成的探测，按 `id` 关联条目。先记录退出码，再解析非空 stdout：单项失败时其余结果仍可用。没有结果的目标看 stderr；不能用 `success` 代替权限检查。详见[实时结果](../reference/cli/probe.md#机器协议)。

## 给多个环境添加同一标签

在 `kubenav tui` 目录里用 `Space` 勾选条目，再按 `E`。选「保留分组」，在新增标签中输入 `shared-tag`，移除标签留空。核对预览里的 ID 和隐藏项数量，再选择保存。退出后用 `kubenav ls --tag shared-tag` 检查共享库中的结果。

如果不想修改被筛选隐藏的条目，先取消预览，按 `x` 清除筛选，再逐项取消勾选。大写 `X` 则会清除所有勾选。

如果保存后提示无法重新读取配置库，先关闭弹窗，再按 `Enter` 重读。查看最新标签和勾选项，确认哪些修改仍需提交。重读本身不会再次保存。

## 先缩小范围

```sh
kubenav ls                 # 全部条目
kubenav ls prod            # 搜索词：名称、ID、分组、标签
kubenav ls --group platform
```

`QUERY` 按空白拆成多个词，每个词都必须命中条目的 ID、名称、分组或标签，多词之间是 AND。匹配是忽略大小写的按顺序模糊匹配，不是精确等值。

## 组合精确筛选

`--group`、`--tag`、`--namespace`、`--context`、`--status` 都是精确匹配，彼此之间以及与 `QUERY` 之间都是 AND：

```sh
kubenav ls --group platform --tag prod
kubenav ls --tag prod,core                    # 逗号分隔等价于多次 --tag
kubenav ls --tag prod --tag core              # 两个标签都必须存在
kubenav ls --namespace team --context prod-ctx
kubenav ls --status available
kubenav ls --group platform --tag prod west   # 先筛选，再在结果里搜索 west
```

| 选项 | 匹配对象 | 备注 |
| --- | --- | --- |
| `--group` | 分组 | 忽略大小写 |
| `--tag` | 标签 | 可重复；逗号分隔；所有标签必须同时存在 |
| `--namespace` | 生效命名空间 | 未显式设置时按 `default` 匹配 |
| `--context` | 受管 kubeconfig 的 context | 忽略大小写 |
| `--status` | 服务状态 | 配置无效优先，其余为历史服务状态，不按可用性筛选 |

`--status` 使用存储层的英文规范值（如 `available`、`authentication failed`、`not probed`）；中文界面下也可写对应中文标签（如 `可用`、`认证失败`、`未探测`），旧值 `服务可用` 仍等同于 `available`。未知值不报错，只会得到零匹配。

选项可以放在搜索词前后：`kubenav ls --group platform west` 与 `kubenav ls west --group platform` 等价。要搜索字面量 `--group`，用 `kubenav ls -- --group`。

## 给脚本用 JSON / YAML

先用同一版本的 `kubenav` 导出契约，再获取数据。例如：

```sh
kubenav ls --schema > entries.schema.json
kubenav ls --group dev -o json > entries.json
```

用支持 Draft 2020-12 的校验器检查 `entries.json`；若选择 YAML，先解码再校验。`show --schema` 描述单个对象，`current --schema` 中两个条目引用允许为 `null`，`probe --schema` 描述数组。导出时不要带目标、筛选或 `-o`。详见[离线 Schema](../reference/cli/help.md#离线-schema)。

```sh
kubenav ls -o json
kubenav ls -o yaml
kubenav ls -o json --tag prod
```

`-o`/`--output` 接受 `table`（默认）、`json`、`yaml`，不区分大小写。机器输出顶层始终是数组；空库和零匹配都输出 `[]`，不混入提示文字。字段名固定为 camelCase，空标签和空依赖是 `[]`。

常用字段：

| 字段 | 含义 |
| --- | --- |
| `id`、`name`、`context` | 稳定 ID、显示名称、受管 context |
| `group`、`tags`、`description` | 管理信息 |
| `server`、`cluster`、`user` | Kubernetes 引用 |
| `namespace`、`namespaceImplicit` | 生效命名空间，以及它是否来自隐式 `default` |
| `globalDefault` | 全局软链是否指向该条目；不代表当前 shell 的 `KUBECONFIG` |
| `status`、`configProblem` | 列表状态与配置问题原文 |
| `configPath`、`source` | 受管 YAML 路径和导入来源 |
| `probe`、`dependencies` | 上次探测历史和外部认证/证书依赖 |

`jq` 示例：

```sh
kubenav ls -o json | jq -r '.[].name'
kubenav ls -o json | jq -r '.[] | select(.globalDefault) | .name'
kubenav ls -o json | jq -r '.[] | [.name, .namespace, .status] | @tsv'
```

`yq` 示例（v4 语法）：

```sh
kubenav ls -o yaml | yq '.[].name'
kubenav ls -o yaml | yq '.[] | select(.status == "available") | .name'
```

机器输出包含 `configPath`、完整 ID、context 和用户引用，不要把结果直接写进不受信任的日志或外部服务。

## 人读格式的边界

`table` 是给人看的：标题、表头、分隔线和状态短词会随语言、终端宽度和颜色能力变化，不作为脚本契约。

- 宽屏优先显示名称、命名空间、可用性和 API 地址。分组、标签、Kubernetes 版本全空时各自省略，放不下时移到续行。版本来自上次探测，地址来自当前配置；配置变化后，旧版本可能不对应新地址。小于 112 列时，分组、标签、版本和地址放到续行；小于 72 列时，命名空间也移到续行。
- 非 TTY 或宽度未知时按 80 列布局，不发送 ANSI。
- 设置 `NO_COLOR`（包括空值）或 `TERM=dumb` 不改变字段和布局；`dumb` 下分隔线、占位和截断改用 ASCII 形式。

需要脚本稳定读取时用 `-o json|yaml`，不要解析 `table` 的列宽或文案。

## 验证

| 想确认 | 命令 |
| --- | --- |
| 标签与搜索词同时生效 | `kubenav ls --tag prod west` |
| 隐式命名空间也能匹配 | `kubenav ls --namespace default` |
| 空结果是合法数组 | `kubenav ls -o json --tag 不存在的标签` |
| 尚未探测的条目 | `kubenav ls --status 'not probed'` |
| 条目顺序 | `kubenav ls -o json \| jq -r '.[].name'` |

成功输出（包括空库和零匹配）退出码为 `0`；参数错误（包括不支持的 `--output`）、读取目录或设置失败为 `1`。`ls` 不读取交互输入，因此没有取消退出码。

## 常见失败

| 现象 | 原因 |
| --- | --- |
| `--status not probed` 搜不到未探测的条目 | `not` 被当作状态，`probed` 成了搜索词。含空格的值要加引号，如 `--status 'authentication failed'` |
| `--status` 没报错但零匹配 | 未知状态值只得到零结果；核对英文规范值或中文标签 |
| `--namespace team` 没有命中 | 条目可能使用隐式 `default`；用 `--namespace default` 或查看 `namespaceImplicit` |
| 脚本解析 `table` 后字段错位 | 人读列宽随终端变化；改用 `-o json`/`-o yaml` |

## 相关文档

- [探测与排障](probe-troubleshooting.md)：核对服务状态、身份和整体结论
- [`kubenav ls`](../reference/cli/ls.md)：选项、字段和退出码的完整契约
- [切换作用域对照](switch-scope.md)：全局默认与实际生效环境的区别
- [`current`](../reference/cli/current.md)：读取当前实际生效的字段
- [界面设计：列表与响应式布局](../design.md)
