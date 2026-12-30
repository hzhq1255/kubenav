# CLI 子进程

> 核对基准：2026-12-30 / 0.6.2 原地切换通知

[命令根包](commands.md)向 [shell](../cli/shell.md) 和 [run](../cli/run.md) 注入同一个 `process.Launcher.Launch`。选择菜单只读取选择行，子进程接收原始标准输入、输出和错误流。

## 启动与回收

1. 将作用域、目标快照和命名空间交给 [activation](activation.md) 的 `Open`。在已有本地会话中原地更新副本，成功后只报告结果。通知失败按 [shell 退出约定](../cli/shell.md) 处理，不重试 `Open`。
2. 新进程继承环境并使用副本的 `KUBECONFIG` 和 `KUBENAV_SESSION`。启动成功后用 `Attach` 记录 PID；登记失败时终止并等待子进程，再回收副本。
3. 等待期间转发 `SIGINT`、`SIGHUP`、`SIGTERM` 和 `SIGQUIT`。非零退出用 `process.Status` 返回，信号退出按 `128 + 信号编号` 表示。
4. `Close` 使用更新后的副本归属。子进程成功但清理失败时返回清理错误；已有错误时保留原错误并向 stderr 告警。

## 交互提示

新建交互式 shell 要求输入为终端且错误流位于前台。登记成功后提示进入，等待结束后提示返回。子进程可在进入提示前输出。无法取得终端状态或启用 `TOSTOP` 时跳过提示；写提示期间仅在当前线程屏蔽 `SIGTTOU`，写完恢复原掩码。

`go test -race ./internal/cli/process ./internal/commands -run 'Launch|Shell|Run|Child|Session|Signal'` 验证线程掩码、标准流、状态和清理。实际交互与插件行为另见[测试规范](../../testing.md)。
