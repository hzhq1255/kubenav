# zsh 集成

> 核对基准：2026-12-24 / 0.5.0

## 已能运行 `kubenav`，怎样启用 `kn` 和补全？

先按[安装说明](../../README.md#安装)准备同一版本的二进制和插件。在 zsh 中运行 `whence -w kubenav kn`，确认 `kubenav` 是 `command`。若 `kn` 已有用途，先看下方的改名步骤。

将以下内容放入 `~/.zshrc`，把路径换成可信的本地插件路径。已有 `compinit` 时只在它之后加 `source`；使用 Oh My Zsh 的插件列表加载时无需再手动加载。

```zsh
autoload -Uz compinit
compinit
source /path/to/kubenav/kubenav.plugin.zsh
```

新开一个 zsh 终端，检查注册结果：

```zsh
whence -w kubenav kn
print -r -- "${_comps[kubenav]} ${_comps[kn]}"
kn --help
```

默认应看到 `kubenav: command`、`kn: function`，补全函数依次为 `_kubenav_complete` 和 `_kubenav_use_complete`。安装检查只需输入 `kubenav ` 后按 Tab 查看子命令，这一步不打开配置库。

**补全受管目标也会打开配置库。** 输入 `kn ` 或 `kubenav use ` 后按 Tab，即使不按回车，也可能触发旧库迁移。升级前先退出旧版会话、停止旧版写入，核对[迁移与回退说明](backup-restore.md)。确认可以迁移后，再用 `kn ` 加 Tab 检查 `-e`、`--env`、`--unset` 和受管目标。

## 只想让当前终端使用 `dev`

先运行 `kubenav current` 记下当前环境。若已有需要保留的 `KUBECONFIG` 覆盖，请改用[独立会话或单次运行](switch-scope.md)：`kn --unset` 会清除变量，无法还原旧值。

```zsh
kn -e dev
kubenav current --get-context
kn --unset
kubenav current
```

将第二步的 context 与 `kubenav show dev` 对照，最后确认已回到全局默认。`kn -e` 在当前 zsh 导出 `KUBECONFIG`，新启动的子进程会继承。它直接引用共享受管文件，执行 `kubenav ns` 可能影响其他使用者。需要独立副本时用 `kubenav shell` 或 `kubenav run`。

**省略 `-e` 会改变切换范围。** `kn dev` 转发给 `kubenav use dev`，普通终端中会切换全局默认。若当前终端仍有环境覆盖，用 `kubenav current` 核对实际生效的配置。

## 快捷命令冲突或补全失效

- **提示 `shortcut unavailable`**：插件保留已有命令和补全。先用 `whence -w knav` 检查新名字，在加载插件或 Oh My Zsh 之前写入 `KUBENAV_ALIAS=knav`，新开终端后用 `knav --help` 验证。上面的 `kn` 也相应换成 `knav`。
- **有快捷命令，按 Tab 没有预期候选**：检查 `compinit` 与插件的加载顺序。若 `_comps[kubenav]` 已指向其他函数，插件会保留原注册。核对旧插件配置，避免重复加载。
- **`kubenav -e` 报错或隔离会话拒绝切换**：环境选项只属于 zsh 快捷入口。独立会话中不能用 `kn -e` 或 `kn --unset` 脱离副本；退出会话后在父终端操作。详见 [`use` 的环境选项](../modules/commands/activation/use.md#当前终端的环境变量)。
