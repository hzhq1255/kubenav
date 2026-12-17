# `kubenav shell`

> 核对基准：2026-12-17 / 0.4.0 工作区

`kubenav shell [NAME|ID] [-n NAMESPACE] [--shell PROGRAM]` 按 [use](use.md) 的规则选择条目。`-n` 等价于 `--namespace`，仅覆盖副本中的当前 context。

按 `--shell`、非空 `$SHELL`、`/bin/sh` 的顺序选择程序，以 `-i` 启动交互式非登录 Shell。程序名不作命令行解释。子进程继承标准流，`KUBECONFIG` 指向库外私有副本。启动失败或正常结束时清理，`exit` 或 Ctrl+D 返回父终端。父终端的配置入口不变。

会话中再次 `shell` 只切换副本，不叠加进程；拒绝再次指定 `--shell`。`run` 内不能启动 `kubenav shell`。删除来源不会删除存活的副本。库管理命令仍操作真实配置库。

取消选择返回 `2`，参数、校验或启动错误返回 `1`；启动后透传进程退出状态。
