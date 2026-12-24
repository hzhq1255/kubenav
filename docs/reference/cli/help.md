# 帮助与补全

> 核对基准：2026-12-24 / 0.5.0 V05

`kubenav -h` / `--help` 显示全局帮助。`kubenav COMMAND -h` / `--help` 显示子命令用法、说明和选项，输出到 stdout 并返回 `0`，不选择目标、不启动子进程。`kubenav help` 和未知命令返回 `1`。

选项可在位置参数前后；短选项用单横杠，长选项用双横杠。`--` 后保留字面参数，例如 `use -- --help`。`run dev -- kubectl --help` 把帮助参数交给 kubectl。

## 目标匹配

| 调用 | 只有标签 `prod` 命中一项 | 名称 `Alpha` 重复 |
| --- | --- | --- |
| [`use`](use.md)、人读 [`show`](show.md) 和 [`probe`](probe.md) | 模糊搜索后使用该项 | 提示选择 |
| [`run`](run.md)、指定目标的 [`path`](path.md)、指定目标的 `show` 和 `probe` 的 JSON 或 YAML 输出 | 返回 `1` | 返回 `1`，改用完整 ID |

后一组只接受完整 ID 或区分大小写的唯一精确名称。`path --help` 沿用英文，不初始化语言设置；中文说明见全局帮助。

[`repair`](repair.md) 只接受完整 ID。zsh 对 `--from` 补全文件路径，不为修复读取目录补全 ID，以免先触发损坏旧库的迁移。

## 机器协议

- `__command_metadata commands` 每行一个已注册命令；`__command_metadata flags COMMAND` 逐行列出可见选项，短名在长名前。未知命令没有选项输出。元数据不打开配置库。
- `__complete` 按目录顺序输出 ID、显示名称成对的行，名称中的控制字符按展示边界替换。空库输出为空。补全参数不参与筛选。
- `current --prompt` 和 getter 见 [current](current.md)。数据行不加 ANSI、标签或本地化提示。

- 插件内部使用 `__kn_env select [--] [NAME|ID]`，成功时 stdout 仅一个绝对路径和换行，拒绝冒号、CR 和 LF。菜单与诊断走 stderr。`__kn_env unset` 成功时不输出，`__kn_env help` 提供本地化选项说明。失败或取消时不导出变量。

在 `compinit` 后加载 `kubenav.plugin.zsh`。插件注册命令补全及 `kn`（可提前设置 `KUBENAV_ALIAS`），冲突时提示并保留已有命令和补全。`kn --help` 在 `use` 帮助后列出[环境选项](use.md#当前终端的环境变量)，只有快捷入口补全 `-e`、`--env` 和 `--unset`。插件不定义 `kubenav` 函数或提示符钩子。
