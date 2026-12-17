# 帮助与补全

> 核对基准：2026-12-17 / 0.4.0 工作区

`kubenav -h` / `--help` 显示全局帮助。`kubenav COMMAND -h` / `--help` 显示子命令用法、说明和选项，输出到 stdout 并返回 `0`，不选择目标、不启动子进程。`kubenav help` 和未知命令返回 `1`。

选项可在位置参数前后；短选项用单横杠，长选项用双横杠。`--` 后保留字面参数，例如 `use -- --help`。`run dev -- kubectl --help` 把帮助参数交给 kubectl。

## 机器协议

- `__command_metadata commands` 每行一个已注册命令；`__command_metadata flags COMMAND` 逐行列出可见选项，短名在长名前。未知命令没有选项输出。元数据不打开配置库。
- `__complete` 按目录顺序输出 ID、显示名称成对的行，名称中的控制字符按展示边界替换。空库输出为空。补全参数不参与筛选。
- `current --prompt` 和 getter 见 [current](current.md)。数据行不加 ANSI、标签或本地化提示。

在 `compinit` 后加载 `kubenav.plugin.zsh`。插件注册命令补全及 `kn`（可提前设置 `KUBENAV_ALIAS`），冲突时提示并保留已有命令和补全。快捷命令原样转发给 `kubenav use`。不定义 `kubenav` 函数或提示符钩子。
