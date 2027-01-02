# 使用场景

只执行一次命令时，用 `kubenav run dev -n team-a -- kubectl get pods`；需要交互时运行 `kubenav shell dev -n team-a`，用 `exit` 返回。两者都使用独立副本。仅在明确要更新全局默认时执行 `kubenav use dev`。在目标终端用 `kubenav current -o json` 核对 `scope` 和 `effective`。

## 常用命令

选择器提示目标已变化时，重新查看条目，核对名称、API 地址和命名空间后再选择。不要自动改用旧 ID 重试：直接指定 ID 会使用该条目的当前配置。

0.7.0 的全局 `use` 菜单在确认时会检查默认标记是否变化；`tui` 在目录交互时更新标记，若按 `u` 时才检测到变化，会先停止本次切换。核对新默认和目标后再决定是否继续。首次导入不切换默认；`run` 需要完整名称或 ID。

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
kubenav probe --all [--timeout 5s]  # 0.7.0 起，前台双流可着色时 stderr 显示已处理数，含失败项
kubenav probe --all -o json      # 0.5 起，按 ID 读取已完成行
kubenav import FILE [--refresh]
kubenav import --legacy
kubenav import --ssh HOST [--remote-path PATH]
kubenav repair ID --from FILE  # 0.5 起，仅修复损坏条目，须确认救援位置
kubenav backup FILE          # 拒绝覆盖已有文件
kubenav restore --to DIR FILE
kubenav rm NAME|ID           # 拒绝删除全局默认条目
kubenav tui                  # 全屏管理界面
```

退出码：`0` 成功、`1` 错误、`2` 显式取消。`run` 和 `shell` 透传子进程退出状态；子进程成功但清理失败时返回 `1`。0.5 起，交互式 `shell` 的进入和返回提示写入 stderr。返回提示不代表成功，脚本不要匹配提示文字。

在 TUI 目录按 `Space` 勾选、`E` 批量编辑分组和标签。0.7.1 起只有已选行显示 `[x]`；焦点在操作栏时，先按 `Tab` 返回目录再切换、编辑、修复、探测或删除条目。确认前核对完整 ID 和被筛选隐藏的勾选项。`X` 清空勾选，`x` 只清筛选。CLI `edit` 仍一次编辑一个条目。

0.7.1 起，`ls` 的图例和探测时效见 `kubenav ls --help`，全屏目录和环境选择器的图例见 `?`。人读命名空间统一显示生效值。要区分未设置和明确写入的 `default`，读取 `ls -o json` 的 `namespaceImplicit` 或 `current -o json` 的 `effective.namespaceImplicit`。更新后的 zsh 插件不会在 `shell`、`run` 的 `-n` 值位置补环境名。

`use QUERY` 的模糊搜索包含 ID，短词可能仅命中隐藏 ID 并直接切换。自动化先用 `ls -o json` 核对条目，再传完整 ID。交互选择器内用连续子串搜索，不按隐藏 ID 过滤；`Tab` 可核对用户引用与 API 来源。

0.6 起，TUI 操作后若目录重读失败，先查看弹窗里的操作结果和恢复目标路径。关闭弹窗后按 `Enter` 只重读目录，或按 `q`、`Esc`、`Ctrl-C` 退出。重读失败不能据此判断写入失败；核对最新状态前不要重复提交。

0.5 起，交互式导入向导和 TUI 的本地文件路径支持 `Tab` 补全。脚本直接传文件路径，不向管道发送 `Tab`。SSH 路径不补全。

## 已知限制

- `kubenav COMMAND --help` 查看子命令。选项可在目标前后；`--` 结束解析。0.4 移除了 `help` 子命令、顶层名称简写和二进制的 `-e` / `--env`；zsh 快捷入口 `kn -e` 仍可用。

## 命名空间切换

`kubenav ns` 打开选择器，先立即渲染本地候选，再在后台从 `GET /api/v1/namespaces` 刷新。集群可达时以服务端列表为准；不可达时回退到本地已知命名空间加 `default`，并显示原因（权限不足、超时、需要外部认证等）。`kubenav ns NAME` 直接切换。

0.7.0 的全屏 `ns` 初始焦点优先定位当前命名空间。核对顶部的共享条目或会话副本、context 和焦点全名后再确认，按 `?` 查看键位。`tui` 导入选择与管理信息表单可按 `F1` 查看详情，按 `Esc` 返回表单；在表单内按 `Esc` 会取消整批导入。刷新时若提示核对 API 地址，先翻页核对，再决定是否确认。

在独立会话内只改副本。普通终端会写入共享受管 YAML，影响所有直接使用该条目的终端。

前提：生效配置必须是受管条目（不能是库外 kubeconfig）。如果 YAML 被 `kubens`、`kubectx` 等工具改过，KubeNav 会以磁盘当前文件为准，结构有效时自动接管并更新摘要。若生成候选或确认时提示目标已变化，重新执行 `kubenav ns` 并核对目标，不沿用旧编号。`kubenav ns NAME` 可离线使用，只校验名称是否符合 DNS-1123，不确认命名空间是否真实存在，拼写错误也会写入。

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
