# `kubenav help`

> 核对基准：2026-12-15 / v0.3.1-dev 工作区

显示 CLI 的命令、选项和设置入口。帮助内容按任务分组，但命令和选项仍来自 Cobra 注册，不维护第二份定义。本页同时说明 `__complete`、`__command_metadata` 等机器入口的边界。

## 语法

```sh
kubenav help
kubenav help COMMAND
kubenav --help
kubenav -h
```

## 选项

无选项。根位置的首个参数是 `help`、`--help` 或 `-h` 时显示帮助；`help COMMAND` 显示已注册子命令的用法、说明和选项，未知命令或多余的后续参数退回全局帮助。

- `kubenav help COMMAND` 在根位置解析；`kubenav use --help`、`kubenav ls --help`、`kubenav current --help` 等子命令位置仍不提供统一的 `-h/--help`：有的按名称或数据解析，有的按参数错误拒绝。需要子命令帮助时使用 `kubenav help COMMAND`。
- `kubenav` 裸调用不是帮助入口，会进入 [`use`](use.md) 的选择流程。
- 帮助不列出 `__complete`、`__command_metadata`、`current --prompt` 或隐藏选项；这些是脚本或传输层入口，不作为公开操作展示。

## 行为

帮助输出按以下顺序生成：

1. 一句话说明「KubeNav 按 Kubernetes 上下文管理 kubeconfig。」；
2. 「常用示例」：搜索并切换全局默认、仅切换当前 zsh 会话、查看实际生效配置；
3. 「切换与查询」：`use`、`current`、`ns`、`ls`、`show` 及各自已注册选项；
4. 「管理与验证」：`import`、`edit`、`rm`、`probe` 及各自已注册选项；
5. 「配置库与全屏界面」：`backup`、`restore`、`tui`，并补一条 `kubenav help`；
6. 「设置」：说明在 `~/.config/kswitch/config.json`（或 `$XDG_CONFIG_HOME/kswitch/config.json`）中设置 `language` 为 `zh-CN`、`en` 或 `auto`。

- 命令名、选项名、位置参数保持原文；命令说明和选项说明按当前语言本地化。`use` 的选项显示为 `-e, --env`，短选项在前。即使界面为中文，用法中的 `[NAME|ID]`、`[FILE]`、`[NAMESPACE]`、`[QUERY]` 也保持英文原文。
- 隐藏命令、隐藏选项和数据协议不进入公开帮助；帮助中看不到 `current --prompt`，但它仍可用。
- 命令名称缩进两格，选项行再缩进两格（共四格）；帮助说明列在宽屏固定到第 38 列，中等宽度第 32 列；名称过长或窄屏放不下时说明移到下一行并缩进。

## 输出（人读）

输出到 stdout，是分组帮助，不是逐命令的 `--help` 页面：

```text
KubeNav 按 Kubernetes 上下文管理 kubeconfig。

常用示例
  kubenav                       搜索并切换全局默认
  kubenav -e dev                仅切换当前 zsh 会话
  kubenav current               查看实际生效配置

切换与查询
  kubenav use [NAME|ID]         切换全局默认；-e 输出路径，由 zsh 插件导出 KUBECONFIG
    -e, --env                   切换当前 zsh 会话
  ...
```

- `≥112` 列说明列固定在第 38 列，便于扫描命令与说明；`72–111` 列固定在第 32 列；`<72` 列每项先输出命令，再在下一行缩进输出说明。
- 帮助正文不是表格，不画框；命令名使用焦点色，说明列使用普通文字，标题可加粗。
- 非 TTY、`NO_COLOR` 和 `TERM=dumb` 不改变分组、名称或说明；只去掉 ANSI。窄 TTY 的换行不截断命令或选项。
- 帮助页不输出 kubeconfig、凭据或库内条目；它不是列表或详情视图。

## 退出码

| 情况 | 退出码 |
| --- | --- |
| 显示帮助 | `0` |
| 设置或路径读取失败 | `1` |
| 交互取消 | 不适用；本命令不读取交互输入 |

## 副作用与错误边界

- 根帮助在打开配置库业务用例之前处理，但全局启动仍会先解析路径并加载语言设置：首次运行可能创建配置目录、设置文件和库锁；设置 JSON 无效或语言不受支持时帮助失败，退出码 `1`。它不读取目录条目，也不访问 `~/.kube` 或集群。
- `__command_metadata` 在路径和语言加载之前返回，不产生上述设置/锁副作用；`__complete` 需要读取配置库。
- 帮助不初始化导入、切换、探测、备份等业务用例，不改变任何条目或环境。
- 子命令的形似选项参数不被根帮助抢占：例如 `kubenav use --help` 中的 `--help` 是切换目标名称，`kubenav current --help` 是参数错误；只有 `kubenav help <命令>` 是子命令帮助入口。

## 机器协议

机器入口不经过帮助、列表、详情、宽度、颜色或本地化组件，输出字节和顺序保持既有语义：

- `kubenav __command_metadata commands`：每行一个命令名，按 Cobra 的命令顺序输出当前为 `backup`、`current`、`edit`、`import`、`ls`、`ns`、`probe`、`restore`、`rm`、`show`、`tui`、`use`，最后补 `help`。不初始化配置库，不读取语言设置。
- `kubenav __command_metadata flags NAME`：每行一个选项；有短选项时先短后长（如 `-e`、`--env`），否则输出长选项。选项按长名称排序；命令没有选项或名称未知时输出为空，退出码 `0`。示例：`current` 输出 `--get-cluster`、`--get-config-name`、`--get-context`、`--get-namespace`、`--get-user`。
- `kubenav __complete`：按配置库中的条目顺序（ID 排序）成对输出完整 ID 和显示名称，每个值一行；空库无输出。名称中的控制字符和格式字符替换为 `�`，不添加 ANSI。带尾随参数时仍接受并忽略；读取失败时 stdout 为空、错误写入 stderr、退出码 `1`。该入口不出现在公开帮助中。
- `current --prompt` 和 `current --get-*` 是独立的机器输出，详见 [`current`](current.md)；`-e` 的原始路径与 `KSWITCH-ENV ` 包装载荷详见 [`use`](use.md)。
- 本轮 UI 重设计不改上述命令名、选项、字段顺序、换行、空值和退出码；脚本不要从人读帮助文本反推机器协议。

## 相关文档

- [界面设计：帮助与机器输出边界](../../design.md)
- [架构设计：兼容契约](../../architecture.md#兼容契约)
- [`use`](use.md)
- [`current`](current.md)
