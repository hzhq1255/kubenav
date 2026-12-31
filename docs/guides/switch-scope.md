# 切换作用域对照

> 核对基准：2026-12-31 / 0.7.0 多终端切换

## 换默认集群

导入后先用 `kubenav use` 选择环境。多个终端同时操作时，如果菜单提示全局默认已变，重新打开菜单核对 `*`；在 `tui` 中先核对更新后的默认标记和当前焦点，再决定是否再次按 `u`。

在普通终端执行 `kubenav use dev`。用 `kubenav current -o json` 查看 `globalDefault` 和 `entry`。如果 `scope` 是 `environment`，先用 `kubenav path` 确认是否有显式 `KUBECONFIG` 覆盖默认入口。

## 只切换当前 zsh 的配置路径

```zsh
kn -e dev
kubenav current -o json   # scope 为 environment，globalDefault 不变
kn --unset
kubenav path              # 恢复默认入口
```

也可以用 `kn -e` 交互选择。新建的子进程会继承路径，其他已打开的终端不受影响。`--unset` 直接清除变量，不保留先前的覆盖值。需要临时修改命名空间时用下面的独立副本。

## 只在当前终端换命名空间

```sh
kubenav shell dev -n team-a
kubenav current --get-namespace
kubenav ns team-b
kubenav use staging
exit
```

在交互终端中，先核对进入提示里的 `dev` 和 `team-a`。切换到 staging 时读取其受管命名空间。`exit` 一次即返回父终端，看到返回提示后，直接执行 `ns` 会更新共享受管文件。会话内再次运行 `kubenav shell staging` 只切换副本，不多开一层 Shell。

## 只执行一次

```sh
kubenav run dev -n team-a -- kubectl get pods
kubenav run dev -- kubenav current -o json
```

脚本使用唯一精确名称或完整 ID。第二条应显示 `scope=run`，不继承上一条的 `team-a`。

## 从 0.3 迁移

把 `kubenav dev` 改成 `kubenav use dev`；有插件时可用 `kn dev`。把 `kubenav -e` / `kubenav use --env` 改成 `kn -e`。同步更新插件并新开终端，移除旧提示符回调。若修改过会话里的 `KUBECONFIG` 或库目录，`current` 仍按实际配置读取；切换被拒绝时退出会话后重试。
