# Bash 和 zsh 的 Oh My Posh 提示符

目标：每次渲染显示当前生效的 `⎈|dev:team-a`。只需 `kubenav` 和 Oh My Posh；Bash 不加载 zsh 插件。先运行 `kubenav current --prompt`，确认依次输出显示名称、context、命名空间。受管条目显示名称，库外配置回退到 context。

## 1. 选择启动文件

在目标终端已使用的交互启动文件中查找 `oh-my-posh init`。已有初始化时不要重复执行。修改前先征得用户同意，备份启动文件和主题。

- Bash：通常是 `~/.bashrc`。登录 Shell 需确认登录配置会加载它。初始化示例：`eval "$(oh-my-posh init bash --config "$HOME/.config/oh-my-posh/theme.omp.json")"`。
- zsh：通常是 `~/.zshrc`。初始化示例：`eval "$(oh-my-posh init zsh --config "$HOME/.config/oh-my-posh/theme.omp.json")"`。Oh My Zsh 的自定义文件可能早于主题初始化加载。

macOS 注意：实测 Oh My Posh 33.4.2 生成的初始化代码在系统 Bash 3.2 下会因 `[[ -v MC_SID ]]` 报错。先用 `echo "$BASH_VERSION"` 确认当前 Shell，使用 Bash 5（已验证 5.3.20）或 zsh；无需更改系统默认 Shell。

将示例路径换成实际主题路径。把下面的函数放在初始化**之后**，避免被默认钩子覆盖。若已有自定义 `set_poshcontext`，把读取逻辑提取为单独函数，在原钩子中调用，保留原有功能。

## 2. 每次渲染读取一次

两个 Shell 共用以下代码。读取失败时清除上一次的标签。示例仅显示字母、数字、中文等本地字母数字字符、空格以及 `._:/@-`，避免将提示符控制语法带入渲染。

```sh
set_poshcontext() {
  local snapshot label context ns extra
  unset KUBENAV_POSH_LABEL
  snapshot=$(command kubenav current --prompt 2>/dev/null) || return 0
  {
    IFS= read -r label || return 0
    IFS= read -r context || return 0
    IFS= read -r ns || return 0
    if IFS= read -r extra; then return 0; fi
  } <<EOF
$snapshot
EOF
  [[ -n $label && -n $context && -n $ns ]] || return 0
  case "$label$ns" in
    *[![:alnum:]' '._:/@-]*) return 0 ;;
  esac
  export KUBENAV_POSH_LABEL="$label:$ns"
}
```

## 3. 在主题中加入显示段

将下面的对象加入现有 prompt 块的 `segments` 数组，保留原有样式。如果已有显示集群的段落，只调整其 `template`，避免重复。不要把命令输出传给 `eval`。

```json
{
  "type": "text",
  "style": "plain",
  "template": "{{ if .Env.KUBENAV_POSH_LABEL }}⎈|{{ .Env.KUBENAV_POSH_LABEL }} {{ end }}"
}
```

## 4. 验证和排障

新开终端对比提示符与 `kubenav current --prompt`。在测试库执行 `kubenav shell dev -n team-a`，进入后应显示临时命名空间，`exit` 后恢复。`kubenav run` 只影响子进程，父提示符应保持原样。zsh 可额外验证 `kn -e dev` 和 `kn --unset`，后者会清除已有覆盖。

若提示符为空，手动运行 `kubenav current --prompt` 查看错误，检查名称字符、实际加载的主题及 `typeset -f set_poshcontext`。若出现旧 kswitch 函数找不到的错误，检查 `KUBE_PS1_CLUSTER_FUNCTION` 是否仍引用已卸载的函数；确认后只清除失效引用，并从干净的父进程重开终端。回退时恢复原钩子及主题段。
