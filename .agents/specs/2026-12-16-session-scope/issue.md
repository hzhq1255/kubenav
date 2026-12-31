# 0.4.0：全局、交互会话与单次命令

2026-12-17 · 会话内默认切换副本，`run` 仅支持单目标。对应[路线图](../../../docs/roadmap/history.md)阶段 2a、2b。详见[决策](plan.md)和[任务](task.md)。

`v0.3.1` 的 `-e` 依赖 zsh 包装函数才能改变当前 Shell，且多个终端仍可能通过 `ns` 修改同一份受管配置。目标是让用户不安装插件也能选择操作范围，并让同一集群的两个交互会话独立设置 namespace。

## 会话数据

会话与受管条目共用当前配置库的 `kswitch.db`，只在 `sessions` 表保存会话管理所需的元数据。凭据只留在配置文件中。临时副本和会话记录不参与备份，恢复备份不会重建会话。

## 预期行为

| 操作 | 普通 Shell | 有效的 KubeNav 独立会话 |
| --- | --- | --- |
| `kubenav use NAME` / `kn NAME`（zsh 插件） | 切换全局默认 | 只切换当前会话副本 |
| `kubenav shell NAME` | 创建临时副本并进入交互式子 Shell | 原地切换，不再创建一层 KubeNav Shell |
| `kubenav ns NS` | 沿用现有生效受管条目的写入规则 | 只修改会话副本 |
| `kubenav current` | 显示生效配置及全局默认 | 区分当前会话、来源条目、实际 namespace 和全局默认 |
| `kubenav run NAME或ID -- CMD ...` | 为单个目标创建独立临时副本，命令结束回收 | 同左，不复用或替换外层会话副本 |

`import`、`edit`、`refresh`、`remove`、`backup`、`restore` 等仍操作真实配置库。会话隔离不隔离集群上的资源操作。

删除仍被会话引用的来源时，预览提示已有副本会继续生效。若无全局默认等阻断条件，确认后可删除。已有会话继续使用副本，来源失效时 `current -o json` 返回 `entry: null`。

会话内手动改写 `KUBECONFIG` 后，`current` 展示实际配置。若与会话副本冲突，切换和命名空间写入必须拒绝，并提示 `KUBECONFIG` 已偏离会话副本、操作未执行，可退出当前会话后重试。

`run` 只接受唯一精确名称或稳定 ID，不为选目标读取 stdin。子命令中再次调用 KubeNav 的作用域规则见[决策 23](plan.md)。禁止的是内层 `kubenav shell`，仍可执行 `run dev -- bash`。

## 从 0.3.1 迁移

0.4.0 移除 `kubenav NAME` 和 `kubenav ID` 顶层简写。脚本使用 `kubenav use dev`，加载 zsh 插件后可用 `kn dev`。`kn` 是独立快捷入口，不覆盖 `kubenav`。例如 `kn shell` 选择名为 `shell` 的条目，`kubenav shell` 则进入交互会话选择流程。

0.4.0 直接移除顶层和 `use` 的 `-e` / `--env`。原先依赖插件导出变量的用户，可用 `shell NAME` 进入独立子 Shell，或用 `run NAME -- CMD ...` 执行单次命令。两者都不会修改父 Shell 的环境。仅获取受管路径的脚本改用 `kubenav path NAME`。

## 路径查询

`kubenav path` 查询调用进程的配置入口，无需打开配置库。`KUBECONFIG` 未设置或为空时返回 `~/.kube/config` 展开后的绝对路径，保留软链接入口；非空时原样输出变量值，包括相对路径和按原顺序排列的多路径表达式。正常的 `shell` 和 `run` 环境中，该值即临时副本路径。

`kubenav path NAME` 或 `kubenav path ID` 按唯一精确名称或稳定 ID 查询，核对条目身份和路径归属后输出单个受管文件绝对路径，不受调用方的 `KUBECONFIG` 影响。不做模糊匹配。

两种模式均不交互、不联网、不写入、不解析 kubeconfig 正文。只要路径可确定，即使文件缺失、软链接悬空或 YAML 损坏也照常返回。成功时 stdout 仅输出路径表达式和末尾换行；条目不存在、重名或无法确认归属时非零退出，stdout 为空，诊断写入 stderr。

`kn path` 等同于 `kubenav use path`，选择名为 `path` 的条目，不执行路径查询。

## 未指定目标时的交互

| 调用 | 普通 Shell | 有效的 KubeNav 独立会话 |
| --- | --- | --- |
| `kubenav` / `kubenav use` / `kn`（zsh 插件） | 选择条目后切换全局默认 | 选择后只切换会话副本 |
| `kubenav shell` | 选择后创建会话 | 选择后原地切换 |
| `kubenav shell -n team-a` | 选择后以 `team-a` 创建会话 | 选择后原地切换，新副本使用 `team-a` |
| `kubenav shell --shell bash` | 选择后启动 bash 会话 | 直接拒绝，不打开选择器 |
| `kubenav ns` | 打开 namespace 选择器 | 同左，选中后只修改会话副本 |
| `kubenav run -- CMD ...` | 缺少目标，报错，不打开选择器、不执行命令 | 同左 |

取消选择不创建会话、不修改已有配置。

## zsh 快捷入口改名

默认快捷入口为 `kn`。可在加载插件前指定其他名称：

```zsh
KUBENAV_ALIAS=knav
source /path/to/kubenav.plugin.zsh
knav dev
```

此时 `knav` 替代下文的 `kn`，参数、帮助和目标补全规则相同。若所选名称已被占用，插件提示换名，不覆盖已有命令或补全；仍可使用 `kubenav use dev`。

## 帮助入口

`kubenav help` 迁移为 `kubenav -h` 或 `kubenav --help`，`kubenav help use` 迁移为 `kubenav use -h` 或 `kubenav use --help`。旧入口按未知命令处理，不切换环境。裸 `kubenav` 仍打开选择器。`kn -h` 和 `kn --help` 复用 `use` 帮助。

`kubenav run --help` 直接显示 KubeNav 的 `run` 帮助，无需目标。`kubenav run dev -- kubectl --help` 则把 `--help` 传给 kubectl。

## 选项与特殊名称

`kubenav ls -o json dev` 与 `kubenav ls dev -o json` 等价。未知选项报错，不触发切换。`kn help` 选择名为 `help` 的条目，`kn --help` 显示帮助，`kn -- --help` 与 `kubenav use -- --help` 都选择名为 `--help` 的条目。F05 保留 `kn -e [NAME|ID]` / `kn --env` 设置当前 zsh 的共享文件路径，`kn --unset` 清除覆盖；隔离会话内拒绝两种操作。`kn -- -e` 则按字面名称选择。

## 选择交互 Shell

```sh
kubenav shell dev
kubenav shell dev --shell bash -n team-a
```

创建会话时优先使用 `--shell` 指定的程序，否则读取 `$SHELL`，变量未设置或为空时使用 `/bin/sh`。启动交互式、非登录 Shell。显式指定的程序无法启动时报告错误并清理副本，不改用其他 Shell。

`--shell` 仅用于创建会话。已有会话内即使指定了目标（如 `kubenav shell prod --shell bash`），也应在切换前拒绝并提示先退出当前会话。省略 `--shell` 时可原地切换，包括 `kubenav shell prod -n team-a`。

`shell dev --shell bash` 建立由 KubeNav 管理的交互会话；`run dev -- bash` 仅将 bash 当作本次要执行的程序。

## 指定默认命名空间

```sh
kubenav shell dev -n team-a
kubenav run dev --namespace team-b -- kubectl get pods
```

两条命令都接受 `-n NS` 和 `--namespace NS`。在 `team-a` 会话内执行第二条命令，只有本次 `run` 的副本使用 `team-b`；返回后会话仍是 `team-a`，原受管配置不变。`run` 的首个 `--` 之后出现的 `-n` 属于目标程序。

每次成功切换会话目标，都从目标最新的受管配置重新生成副本。未指定 `-n` 时使用目标自身的 namespace。例如从 `shell dev -n team-a` 切到 `prod` 再切回 `dev`，使用 `dev` 当前的受管配置，不恢复临时设置的 `team-a`。

## `run` 单目标执行与自动化

```sh
kubenav ls --group platform --tag prod -o json
kubenav run "$ENTRY_ID" -n team-a -- kubectl get pods -o json
```

`run` 每次只接受一个名称或稳定 ID，目标不唯一时不执行。分组和标签筛选由 `ls` 提供，脚本可从结果中取得稳定 ID 后分别调用 `run`。分隔符后的 `-o json` 由目标程序处理，`run` 原样透传输出。

## 交互与长连接

```sh
kubenav run dev -- kubectl exec -it nginx -- sh
kubenav run dev -- kubectl logs -f nginx
kubenav run dev -- kubectl get pods -w
```

“单次”指一次进程调用，不限制运行时长。首个 `--` 后的参数原样交给目标程序，包括后续的 `--`。保留终端交互、管道、重定向和实时输出，不向标准输出添加提示。持续运行或挂起期间保留副本，命令退出后回收。

## 验收示例

父 Shell 未设置 `KUBECONFIG`，全局默认是 `dev`。进入 `kubenav shell test`，执行 `kubenav use prod`（加载插件时也可用 `kn prod`）和 `kubenav ns team-a`。此时会话使用 `prod/team-a`，全局仍为 `dev`，另一会话和原始 `prod` 条目均不变。

在会话内执行 `kubenav use staging`，只有会话切换到 `staging`，全局仍为 `dev`。再执行 `kubenav shell test` 不增加层级，一次 `exit` 即返回父 Shell，父 Shell 仍跟随全局默认 `dev`。此时执行 `kubenav use staging` 才会切换全局。若父 Shell 原有自定义 `KUBECONFIG`，返回后仍以原值为准。
