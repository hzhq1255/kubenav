# 首次接管与回退

> 核对基准：2026-12-23 / 0.4.5 开发工作区

假设 `~/.kube/config` 是可信的普通文件，当前 context 为 `dev`，新条目取名 `my-dev`。按实际情况替换这两个名称。操作会影响所有使用全局默认的终端。请在同一个普通终端逐段执行，先退出 `kubenav shell` 或 `run`，确认 `KUBECONFIG` 未设置，期间暂停其他切换和写入。任一步失败都先停下。

## 1. 备份普通文件

```sh
cfg="$HOME/.kube/config"
test -f "$cfg" && test ! -L "$cfg"
```

检查成功后，用新建的私有目录存放含凭据的副本，记下打印的目录路径。`kubenav backup` 只备份受管库，不包含这个库外文件。外部引用的证书、密钥等仍需保留在原处。

```sh
saved=$(mktemp -d "$HOME/.kube/before-kubenav.XXXXXX") &&
  printf '%s\n' "$saved" &&
  cp "$cfg" "$saved/backup" &&
  cmp "$cfg" "$saved/backup"
```

## 2. 从原路径导入

```sh
kubenav import --context dev --name my-dev --no-edit "$cfg"
kubenav show my-dev -o json
managed=$(kubenav path my-dev)
```

预览时核对来源、context 和 API 地址，再输入 `y`。核对 `show` 的 `context`、`server` 和 `configPath`，确认 `configProblem` 为空。重名时先核对 `kubenav ls -o json`，后续命令用完整 ID 代替 `my-dev`。若取消、跳过或目标不符，保留原入口，暂停操作。

## 3. 保留原文件，再切换

普通文件仍在时，`use` 会拒绝覆盖。确认内容与备份一致后再移走原件：

```sh
cmp "$cfg" "$saved/backup" &&
  mv -n "$cfg" "$saved/original" &&
  kubenav use my-dev
```

```sh
test -L "$cfg" && test "$(readlink "$cfg")" = "$managed"
kubenav current
kubenav current --get-config-name
kubenav current --get-context
```

软链应指向刚才查到的受管路径。`current` 显示生效入口为全局默认，两个查询依次输出 `my-dev`、`dev`。仅看 context 名称无法区分切换前后。此后原路径已指向受管文件，别把它当成原始来源做 `--refresh`。

## 4. 恢复原入口

如已换终端，先重新设置 `cfg`，把 `saved` 设为记下的目录，并重新查询 `managed`。确认原件与备份相同。仅当入口仍是本次创建的软链时，才把链接移开；切换失败且入口为空时可直接恢复原件。

```sh
cmp "$saved/original" "$saved/backup" &&
  if test -L "$cfg" && test "$(readlink "$cfg")" = "$managed"; then
    mv -n "$cfg" "$saved/link"
  fi
```

```sh
if test ! -e "$cfg" && test ! -L "$cfg"; then
  mv -n "$saved/original" "$cfg"
fi
test -f "$cfg" && test ! -L "$cfg" && cmp "$cfg" "$saved/backup"
kubenav current
```

若入口已变成其他链接或文件，停止并核对，勿强制覆盖。恢复后 `cmp` 应无输出且退出 `0`，`current` 显示库外配置 `dev`。受管条目和私有备份都保留。
