---
name: kubenav
description: 使用 KubeNav 管理 Kubernetes kubeconfig。切换集群、context 或 namespace，开启隔离会话、单次执行命令、导入迁移配置、探测 API Server、备份恢复、排查切换未生效，或询问 kubenav TUI、zsh 快捷命令、受管库、摘要和机器输出时使用。
compatibility: 需要 PATH 中的 kubenav。SSH 交互密码认证从 0.5 起支持，0.4 要求非交互登录。zsh 插件仅用于补全和快捷入口。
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
- `use` 成功摘要描述切换目标，当前终端实际生效的配置还取决于 `KUBECONFIG`。列表中的 `#序号` 只用于区分显示名，自动化按完整 ID 操作。
- 需要用户持续交互时，在目标终端执行 `kubenav shell NAME [-n NS]`，`exit` 返回父 Shell。代理只执行一次命令时用 `kubenav run NAME [-n NS] -- CMD ...`，使用唯一精确名称或完整 ID。
- `shell` 编号菜单之后的输入交给子进程。只有目标名以 `-` 开头时才用 `kubenav run -- -name -- CMD`。交互式 `ns` 若提示配置变化，重新核对目标并打开菜单，不要直接重放旧选择。
- `shell` / `run` 内 `use`、`ns` 和 TUI 切换只改副本；管理命令仍写真实库。切换不会记忆临时 namespace。允许嵌套 `run`，禁止从 `run` 启动 `kubenav shell`。

`KUBECONFIG` 优先于全局软链，子进程可继承。先检查 `kubenav path` 和 `kubenav current -o json`。标记缺失但仍指向已登记副本、标记与路径冲突或文件被替换时，退出会话后重试，不要强制清除标记或递归删除临时目录。

## 命令速查与参考

按当前任务读取对应说明：

| 任务 | 入口与参考 |
| --- | --- |
| 安装、更新或卸载 zsh 插件 | [二进制、原生 zsh 和 Oh My Zsh](references/installation.md) |
| 提示符显示环境和命名空间 | [Bash、zsh 接入 Oh My Posh](references/oh-my-posh.md) |
| 查看、切换、选择器和命名空间 | `ls`、`show NAME`、`use NAME`、`ns`、`tui`，见[使用场景](references/usage.md) |
| 自动化和有效配置判断 | `current -o json`、`ls -o json`、`probe -o json`（0.5 起）、`path`，见[机器输出](references/machine-output.md) |
| 离线确认输出字段（0.5 起） | `ls`、`show`、`current`、`probe` 单独加 `--schema`，不传目标或 `-o` |
| 导入、刷新、修复损坏条目、备份、恢复或删除 | 操作前读[安全边界与恢复](references/safety.md) |
| 切换无效或探测异常 | `current`、`probe NAME`，见[排障](references/troubleshooting.md) |

普通终端的 `ns` 会改共享受管文件。zsh 的 `kn -e NAME` 仅在调用它的终端设置 `KUBECONFIG`，仍引用共享文件；`kn --unset` 清除覆盖。隔离会话禁用这两个操作。只接受可信导入源，备份含未加密凭据，不输出配置正文或密钥。

SSH 首次连接或需要密码时，让用户在自己的交互终端核对指纹、直接响应 OpenSSH 提示。不要索取密码、代传密码、安装公钥或降低主机密钥校验。

## 如何判断作用域和风险

`ls` 和 `current` 不发起探测。0.5 起，人读 `ls` 按最近 24 小时的整体结论判断可用性。0.5.1 起，列表保留具体失败原因，历史结果标「上次」。服务状态为 `available` 但整体认证失败的记录，过期后显示「上次：认证失败」。旧库仅有服务状态时沿用历史状态。TUI 目录、`--status` 和机器输出仍使用服务状态。需要实时判断时运行 `probe`。

- **“只在当前终端换命名空间。”** 已进入独立会话可用 `ns`；否则在目标终端用 `kubenav shell NAME -n team-a`。
- **“另一个终端仍连旧集群。”** 在该终端检查 `path` 和 `current -o json`。独立会话内执行 `use` 或退出；普通终端确认无需外部配置后才 `unset KUBECONFIG`。
- **服务可用，但身份未确认。** `probe -o json` 的 `authentication.status` 为 `unsupported`（旧版提示“身份检查接口不可用”）时，所有尝试的身份检查接口均未提供可用结果。不能据此判断凭据失效或推断集群版本。服务可用且没有其他失败时，整体仍通过；身份检查返回 `401` 或匿名身份时整体失败。
- **“可用”不等于“一切正常”。** 它只证明 API Server 有响应且版本请求成功。授权、RBAC 和工作负载访问不在 probe 的检查范围内。
- **批量或不可逆操作。** 执行 `--legacy` 迁移、refresh、restore 或删除前，先在用户指定路径执行 `backup` 并展示预览。库外配置仍按未受管处理；受管文件的外部修改会自动接管，不要因此拒绝用户。
- **菜单或预览不完整时停止。** 不预填选择或确认。`rm`、`edit`、`restore` 报预览失败时，先恢复可见输出，再重新核对目标。删除预览用完整 ID 辨认条目，不要求用户贴出 API 路径。
- **提交后结果写入失败。** `ns`、`repair` 或会话内的 `shell` 切换可能已经生效。先用 `current -o json` 核对当前配置和命名空间，或用 `show ID -o json` 核对受管条目，不要自动重试。
