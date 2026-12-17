---
name: kubenav
description: 使用 KubeNav 管理 Kubernetes kubeconfig。切换集群、context 或 namespace，开启隔离会话、单次执行命令、导入迁移配置、探测 API Server、备份恢复、排查切换未生效，或询问 kubenav TUI、zsh 快捷命令、受管库、摘要和机器输出时使用。
compatibility: 对应 kubenav 0.4；需要二进制在 PATH 中。zsh 插件仅用于补全和快捷入口。
---

# KubeNav

KubeNav 是一个独立的 Go CLI/TUI，用配置库管理 kubeconfig 条目。每个条目有稳定的 32 位十六进制 ID、显示名称、可选的分组/标签/描述，以及受管 YAML 的摘要。配置库默认位于 `~/.config/kswitch`（遵循 XDG），可用 `KUBENAV_HOME` 覆盖，未设置时回退到旧变量 `KSWITCH_HOME`。库根必须是真实目录而非软链，权限为 `0700`；父目录存在时，KubeNav 会以 `0700` 创建缺失的根。自行创建隔离库时用 `mkdir -m 700`，不要让 `mkdir -p` 按默认 umask 创建。

## 使用前

执行任何命令前，先确认 CLI 可用：

```sh
command -v kubenav
kubenav --help
```

若未安装，阅读 [安装说明](references/installation.md)，先说明安装目标和位置。按实际帮助判断能力。旧版缺少 `shell` 或 `run` 时，告知用户版本差异，不用共享写入替代隔离操作。

先确认作用域：

- 普通终端的 `kubenav use NAME` 修改**全局默认**，原子更新 `~/.kube/config` 软链。
- 需要用户持续交互时，在目标终端执行 `kubenav shell NAME [-n NS]`，`exit` 返回父 Shell。代理只执行一次命令时用 `kubenav run NAME [-n NS] -- CMD ...`，使用唯一精确名称或完整 ID。
- `shell` 编号菜单之后的输入交给子进程。只有目标名以 `-` 开头时才用 `kubenav run -- -name -- CMD`。交互式 `ns` 若提示配置变化，重新核对目标并打开菜单，不要直接重放旧选择。
- `shell` / `run` 内 `use`、`ns` 和 TUI 切换只改副本；管理命令仍写真实库。切换不会记忆临时 namespace。允许嵌套 `run`，禁止从 `run` 启动 `kubenav shell`。

`KUBECONFIG` 优先于全局软链，子进程可继承。先检查 `kubenav path` 和 `kubenav current -o json`。标记缺失但仍指向已登记副本、标记与路径冲突或文件被替换时，退出会话后重试，不要强制清除标记或递归删除临时目录。

## 常用命令

```sh
kubenav                      # 名称优先的交互式选择器
kubenav use NAME             # 切换全局默认；有歧义时打开选择器
kubenav use ID               # 按稳定 ID 精确切换（适合脚本）
kubenav shell NAME -n NS     # 独立交互会话
kubenav run ID -- CMD        # 单次隔离执行
kubenav path [NAME|ID]       # 当前配置入口或受管文件路径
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

退出码：`0` 成功、`1` 错误、`2` 显式取消。`run` 和 `shell` 启动进程后透传退出状态。脚本不要匹配提示文字。

## 已知限制

- `kubenav COMMAND --help` 查看子命令。选项可在目标前后；`--` 结束解析。0.4 移除了 `help` 子命令、顶层名称简写和二进制的 `-e` / `--env`；zsh 快捷入口 `kn -e` 仍可用。

## 机器可读输出

以下格式是稳定契约。人读表格只用于展示，样式可能变化；脚本不要解析 `ls` 默认的 `table` 输出、`show`、`probe` 的输出。`ls -o json|yaml` 是例外，按契约使用。

- `kubenav __complete`：交替输出 `ID` 和名称，每个条目一对，按 ID 升序排列。与 `ls` 的名称排序不同。
- `kubenav current --prompt`：显示名称、context、namespace 各一行。
- `kubenav current --get-config-name|--get-context|--get-user|--get-cluster|--get-namespace`：输出单个值（namespace 为空时回退到 `default`）。适合提示符和脚本。
- `kubenav ls -o json|yaml`：按名称排序的条目数组，包含稳定 ID、context、分组、标签、命名空间（含 `namespaceImplicit`）、API 地址、来源、探测历史、`globalDefault` 和生效 `status`。筛选条件（`--group`、`--tag`、`--namespace`、`--context`、`--status` 和 `QUERY`）先应用，空结果为 `[]`。字段契约见 `docs/reference/cli/ls.md`。
- `kubenav __command_metadata commands|flags CMD`：静态补全元数据。

`show NAME|ID -o json|yaml` 返回 `ls` 的单条对象，只接受精确目标。`current -o json|yaml` 用 `scope` 判断作用域，以 `effective` 和 `configPaths` 确认实际环境，`entry` 与 `globalDefault` 可分别为 null。`path` 原样输出非空 `KUBECONFIG` 或默认入口，指定目标时只查受管路径，不验证 YAML。查询失败无数据输出。

## 命名空间切换

`kubenav ns` 打开选择器，先立即渲染本地候选，再在后台从 `GET /api/v1/namespaces` 刷新。集群可达时以服务端列表为准；不可达时回退到本地已知命名空间加 `default`，并显示原因（权限不足、超时、需要外部认证等）。`kubenav ns NAME` 直接切换。

在独立会话内只改副本。普通终端会写入共享受管 YAML，影响所有直接使用该条目的终端。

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

- 0.4 首次打开旧库时创建并验证 `backups/pre-migration-v1-*.tgz`，再升级活动库。备份含凭据，不含会话；旧版需用 v1 备份恢复到空库。受管文件的合法外部修改可在切换时接管；结构损坏时从备份恢复或重新导入。
- `backup` 生成权限为 `0600` 的未加密归档，其中包含凭据。它拒绝覆盖已有文件。`restore` 只接受不存在或为空的目标，发布前先校验，并且不会改变全局默认。
- 不允许删除当前全局默认条目；先切换到其他条目。
- 执行破坏性操作前，优先查看 `show`/预览输出，并使用用户指定路径做备份。

## zsh 集成

插件 `kubenav.plugin.zsh` 在 `compinit` 后加载，提供补全和 `kn`（默认转交 `kubenav use`）。冲突时先设 `KUBENAV_ALIAS` 改名。插件不覆盖主命令或管理提示符。

仅切换用户当前 zsh 的配置时，在目标终端运行 `kn -e [NAME|ID]` 或 `kn --env dev`；不带目标打开选择器，特殊名称用 `kn -e -- -name`。子进程会继承 `KUBECONFIG`，代理在自己的子进程执行不能修改用户终端。`kn --unset` 清除覆盖而非恢复旧值。仍引用共享文件，`ns` 会改原文件；需要独立副本用 `shell` 或 `run`，其中禁止上述环境操作。

## 选择器

以下按键适用于 `kubenav` 和 `use` 的环境选择器。`ns` 使用独立的命名空间选择器。编号菜单回退时只能输入当前显示的编号；完整 ID 可绕过筛选。

- 输入即过滤；`/` 进入搜索，`Ctrl-U` 清空搜索词，`Esc` 或 `Ctrl-C` 取消。
- `↑/↓`、`PgUp/PgDn`、`Home/End` 移动或翻页，`Enter` 选中。
- `Tab` 打开完整详情，`?` 打开帮助；再次按同一键返回列表，`Esc` 取消整个选择。
- 名称重复时列表显示 `名称 #序号`，只用于人工辨别；脚本定位条目仍走 `__complete` 的 ID/名称对，不要解析 `#序号`。
- 终端小于 36 列 × 12 行时不接受确认，避免选中看不见的行；放大终端后继续。

## 判断题

以下情况没有单一选项能自动做对，需要根据用户的真实意图决定。

- **“只在当前终端换命名空间。”** 已进入独立会话可用 `ns`；否则在目标终端用 `kubenav shell NAME -n team-a`。
- **“另一个终端仍连旧集群。”** 在该终端检查 `path` 和 `current -o json`。独立会话内执行 `use` 或退出；普通终端确认无需外部配置后才 `unset KUBECONFIG`。
- **Probe 的身份列显示“身份检查接口不可用”。** 集群缺少 `SelfSubjectReview`（1.27 及更早版本常见）。这只是附注：服务仍报告可用，命令退出码为 `0`，无需处理。只有 `authentication failed`（401）才表示凭据不可用。
- **“可用”不等于“一切正常”。** 它只证明 API Server 有响应且版本请求成功。授权、RBAC 和工作负载访问不在 probe 的检查范围内。
- **批量或不可逆操作。** 执行 `--legacy` 迁移、refresh、restore 或删除前，先在用户指定路径执行 `backup` 并展示预览。库外配置仍按未受管处理；受管文件的外部修改会自动接管，不要因此拒绝用户。

## 排障

- 切换后看起来没生效：检查 `kubenav current` 和 `echo $KUBECONFIG`。导出的会话配置会覆盖全局默认。
- `default kubeconfig is not a symlink`：`~/.kube/config` 是普通文件；切换前先安全保存或移动它。
- 受管 YAML 被 `kubens`/`kubectx` 改过：下一次 `use`、`ns`、`probe`、`backup` 或 `show` 会接管当前文件并更新摘要；切换时会提示一次。若文件结构已损坏，才需要从备份恢复或重新导入。
- `current` 显示的是库外配置：`KUBECONFIG` 指向配置库之外的路径；`current` 可以读取，但 `ns` 和受管操作需要先切换到受管条目。
- Probe 显示 `identity review API unavailable`：集群缺少身份检查接口；服务仍报告可用，命令退出码为 `0`。
