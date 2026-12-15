---
name: kubenav
description: 使用 KubeNav（kubenav）在终端管理 Kubernetes kubeconfig：切换集群或 context、修改命名空间、导入或迁移配置、探测 API Server、备份与恢复配置库。当用户要切换环境、修改 namespace、导入 kubeconfig、检查集群是否可达、备份或恢复配置库、排查切换未生效，或询问 kubenav TUI、zsh 会话切换（kubenav -e）、受管配置库、摘要和机器可读输出时使用。
compatibility: 需要 kubenav 在 PATH 中；可选 zsh 插件用于 kubenav -e。
---

# KubeNav

KubeNav 是一个独立的 Go CLI/TUI，用配置库管理 kubeconfig 条目。每个条目有稳定的 32 位十六进制 ID、显示名称、可选的分组/标签/描述，以及受管 YAML 的摘要。配置库默认位于 `~/.config/kswitch`（遵循 XDG），可用 `KUBENAV_HOME` 覆盖，未设置时回退到旧变量 `KSWITCH_HOME`。库根必须是真实目录而非软链，权限为 `0700`；父目录存在时，KubeNav 会以 `0700` 创建缺失的根。自行创建隔离库时用 `mkdir -m 700`，不要让 `mkdir -p` 按默认 umask 创建。

## 使用前

执行任何命令前，先确认 CLI 可用：

```sh
command -v kubenav
kubenav help
```

如果 `kubenav` 不存在，阅读 [references/installation.md](references/installation.md) 并尝试安装。安装会写入项目之外的位置，先说明要装什么、装到哪里；如果平台不支持、下载失败或缺少构建工具链，报告阻塞原因，不要猜测。如果 `kubenav help` 中缺少下文用到的命令或选项，说明安装的版本比本技能旧：只使用 help 中列出的能力，并告知用户。

几乎所有任务都涉及两种切换作用域：

- `kubenav` / `kubenav use NAME` 修改**全局默认**，原子地把 `~/.kube/config` 重新指向目标。
- `kubenav -e NAME`（或 `use --env`）由插件在当前 zsh 导出 `KUBECONFIG`，子进程会继承，全局默认不变。没有插件时用 `target=$(command kubenav -e NAME) && export KUBECONFIG="$target"`，失败时保留原值。

`KUBECONFIG` 优先于全局软链。因此之前执行过 `kubenav -e` 的 shell 会一直使用自己的配置，直到 `unset KUBECONFIG`。

## 常用命令

```sh
kubenav                      # 名称优先的交互式选择器
kubenav use NAME             # 切换全局默认；有歧义时打开选择器
kubenav use ID               # 按稳定 ID 精确切换（适合脚本）
kubenav -e NAME              # 只切换当前 shell（需要 zsh 插件）
kubenav current              # 生效 context、引用、来源、全局默认和上次探测
kubenav ls [--group G] [--tag T] [--namespace NS] [--context CTX] [--status S] [QUERY]
kubenav ls -o json|yaml [QUERY]   # 机器可读条目数组
kubenav show NAME|ID
kubenav edit NAME|ID         # 只改名称/分组/标签/描述
kubenav ns [NAMESPACE]       # 修改当前生效受管条目的命名空间
kubenav probe [--timeout 5s] [NAME|ID]
kubenav probe --all [--timeout 5s]
kubenav import [--legacy|--ssh HOST|--refresh] FILE
kubenav backup FILE          # 拒绝覆盖已有文件
kubenav restore --to DIR FILE
kubenav rm NAME|ID           # 拒绝删除全局默认条目
kubenav tui                  # 全屏管理界面
```

退出码：`0` 成功、`1` 错误、`2` 显式取消（选择器按 `Esc`、拒绝确认、编号菜单输入 `q`）。脚本应按退出码分支，不要匹配提示文字。

## 已知限制

- 没有子命令帮助。`kubenav help ns` 输出的仍是全局帮助；`kubenav ns --help` 会把 `--help` 当成命名空间参数并校验失败。`import`、`probe`、`ls` 等带选项的命令，从全局帮助中查看其选项。
- 选项必须写在位置参数之前（例如 `kubenav probe --timeout 5s NAME`）。标准库 `flag` 在遇到首个位置参数后停止解析，写在后面的选项会被当成多余参数并报参数错误。

## 机器可读输出

以下格式是稳定契约。人读表格只用于展示，样式可能变化；脚本不要解析 `ls` 默认的 `table` 输出、`show`、`probe` 的输出。`ls -o json|yaml` 是例外，按契约使用。

- `kubenav __complete`：交替输出 `ID` 和名称，每个条目一对，按 ID 升序排列。与 `ls` 的名称排序不同。
- `kubenav current --prompt`：输出三行，依次是显示名称、context、namespace。zsh 提示符钩子使用的就是它。
- `kubenav current --get-config-name|--get-context|--get-user|--get-cluster|--get-namespace`：输出单个值（namespace 为空时回退到 `default`）。适合提示符和脚本。
- `kubenav ls -o json|yaml`：按名称排序的条目数组，包含稳定 ID、context、分组、标签、命名空间（含 `namespaceImplicit`）、API 地址、来源、探测历史、`globalDefault` 和生效 `status`。筛选条件（`--group`、`--tag`、`--namespace`、`--context`、`--status` 和 `QUERY`）先应用，空结果为 `[]`。字段契约见 `docs/reference/cli/ls.md`。
- `kubenav __command_metadata commands|flags CMD`：静态补全元数据。

`kubenav -e` 在标准输出只打印路径。包装模式下，插件会先消费一行内部前缀 `KSWITCH-ENV`；不要基于这个前缀构造脚本。

## 命名空间切换

`kubenav ns` 打开选择器，先立即渲染本地候选，再在后台从 `GET /api/v1/namespaces` 刷新。集群可达时以服务端列表为准；不可达时回退到本地已知命名空间加 `default`，并显示原因（权限不足、超时、需要外部认证等）。`kubenav ns NAME` 直接切换。

修改会写入当前生效受管条目的 YAML，因此所有使用该条目的终端都会看到变化。ID、分组、标签、描述和探测历史保持不变，只有摘要和命名空间变化。

前提：生效配置必须是受管条目（不能是库外 kubeconfig）。如果 YAML 被 `kubens`、`kubectx` 等工具改过，KubeNav 会以磁盘当前文件为准，结构有效时自动接管并更新摘要；`ns` 随后覆盖当前 context 的 namespace。只有文件无法解析或 context 不匹配时才失败。`kubenav ns NAME` 可离线使用，只校验名称是否符合 DNS-1123，不确认命名空间是否真实存在，拼写错误也会写入。

## Probe 语义

`probe` 回答的是**“API Server 是否可用”**，不是“我是什么身份”。

- 状态列由 `GET /version` 决定：`available`（中文界面显示「可用」）、`authentication failed`、`permission denied`、`TLS error`、`network unavailable`、`timeout`、`invalid config`、`invalid service response`、`unexpected service HTTP status`、`external authentication required`。
- 身份列只是附注：`SelfSubjectReview` 按 `v1 → v1beta1 → v1alpha1` 尝试，且只在 `404/405/410` 时回退。旧集群显示 `identity review API unavailable` **不是**失败。
- 只有服务不可用或身份检查返回 `401` 时，该行才算失败。
- `ls` 和受管条目的 `current` 显示探测历史，不访问 API Server。确认当前可用性需重新运行 `kubenav probe`。

## 导入与兼容

- 本地导入会内嵌引用的 CA/证书/私钥/token 文件；SSH 导入在远端读取这些文件。导入不会改写源文件或默认软链。
- `--no-edit` 只跳过管理信息编辑，写入仍会要求确认；没有 `--yes` 选项。
- 导入按受管 YAML 摘要去重：完全相同的内容会以 `identical to` 跳过。只改显示名称不会产生新条目，YAML 必须不同。如果只是想复制条目来换命名空间，必须同时修改 context 名称，否则副本会被跳过。
- `--refresh` 保留 ID、路径和管理信息，清除过期的探测结果；如果预览后目录发生变化会拒绝提交。
- 旧 `config-*` 文件通过 `--legacy` 导入，源文件不会被移动。
- 导入、探测、备份和命名空间列表都不会运行 kubeconfig 中的 `exec` 或 `auth-provider` 程序。

## 安全与恢复

- 受管 YAML 归 KubeNav 管理，但外部写入不再作为错误。KubeNav 读取时以磁盘当前文件为准：结构有效就更新目录摘要并继续，`use`/`-e` 切换前提示「配置已更新，切换将使用当前文件。」，`ns` 覆盖目标字段。`kubens`、`kubectx` 产生的修改因此可以直接继续使用。只有文件无法解析、context 不匹配或引用失效时才失败；此时从备份恢复或重新导入。
- `backup` 生成权限为 `0600` 的未加密归档，其中包含凭据。它拒绝覆盖已有文件。`restore` 只接受不存在或为空的目标，发布前先校验，并且不会改变全局默认。
- 不允许删除当前全局默认条目；先切换到其他条目。
- 执行破坏性操作前，优先查看 `show`/预览输出，并使用用户指定路径做备份。

## zsh 集成

插件 `kubenav.plugin.zsh` 负责应用 `-e` 和补全。目标必须是单个存在的普通文件的绝对路径，异常输出不写入 `KUBECONFIG`。每轮 `precmd` 调用一次 `current --prompt`，不跨轮缓存，`KUBE_PS1_*` 只供当前 shell 展示。读取失败会清空显示，连续失败只提示一次。排查时直接运行 `kubenav current --prompt`，并检查插件是否在旧插件之后加载。

## 选择器

以下按键适用于 `kubenav` 和 `use` 的环境选择器。`ns` 使用独立的命名空间选择器。编号菜单回退时只能输入当前显示的编号；完整 ID 可绕过筛选。

- 输入即过滤；`/` 进入搜索，`Ctrl-U` 清空搜索词，`Esc` 或 `Ctrl-C` 取消。
- `↑/↓`、`PgUp/PgDn`、`Home/End` 移动或翻页，`Enter` 选中。
- `Tab` 打开完整详情，`?` 打开帮助；再次按同一键返回列表，`Esc` 取消整个选择。
- 名称重复时列表显示 `名称 #序号`，只用于人工辨别；脚本定位条目仍走 `__complete` 的 ID/名称对，不要解析 `#序号`。
- 终端小于 36 列 × 12 行时不接受确认，避免选中看不见的行；放大终端后继续。

## 判断题

以下情况没有单一选项能自动做对，需要根据用户的真实意图决定。

- **“只在当前终端换命名空间。”** 不直接支持：`ns` 写入共享的受管条目，所有使用该条目的终端都会变化。如果用户确实需要隔离，建议为该命名空间单独建条目（复制 YAML，修改 namespace 和 context 名称，导入后 `-e`），或复制一份临时 kubeconfig 只在该 shell 导出。先说明限制，不要悄悄执行 `ns`。
- **“我切换了默认，但另一个终端还连着旧集群。”** 那个终端很可能导出了 `KUBECONFIG`（通常来自之前的 `-e`）。`KUBECONFIG` 的优先级高于全局软链。处理方式是 `unset KUBECONFIG`，或在那个会话里显式切换。
- **Probe 的身份列显示“身份检查接口不可用”。** 集群缺少 `SelfSubjectReview`（1.27 及更早版本常见）。这只是附注：服务仍报告可用，命令退出码为 `0`，无需处理。只有 `authentication failed`（401）才表示凭据不可用。
- **“可用”不等于“一切正常”。** 它只证明 API Server 有响应且版本请求成功。授权、RBAC 和工作负载访问不在 probe 的检查范围内。
- **批量或不可逆操作。** 执行 `--legacy` 迁移、refresh、restore 或删除前，先在用户指定路径执行 `backup` 并展示预览。库外配置仍按未受管处理；受管文件的外部修改会自动接管，不要因此拒绝用户。

## 排障

- 切换后看起来没生效：检查 `kubenav current` 和 `echo $KUBECONFIG`。导出的会话配置会覆盖全局默认。
- `default kubeconfig is not a symlink`：`~/.kube/config` 是普通文件；切换前先安全保存或移动它。
- 受管 YAML 被 `kubens`/`kubectx` 改过：下一次 `use`、`ns`、`probe`、`backup` 或 `show` 会接管当前文件并更新摘要；切换时会提示一次。若文件结构已损坏，才需要从备份恢复或重新导入。
- `current` 显示的是库外配置：`KUBECONFIG` 指向配置库之外的路径；`current` 可以读取，但 `ns` 和受管操作需要先切换到受管条目。
- Probe 显示 `identity review API unavailable`：集群缺少身份检查接口；服务仍报告可用，命令退出码为 `0`。
