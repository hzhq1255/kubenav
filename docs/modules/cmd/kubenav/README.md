# `cmd/kubenav`

> 核对基准：2026-12-17 / 0.4.0 工作区

[源码](../../../../cmd/kubenav) · [模块索引](../../README.md)

进程入口：把参数和三条标准流交给 `terminal.Execute`，用返回码退出。本包没有业务逻辑、配置读取或界面。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 传入 `os.Args[1:]`、`os.Stdin`、`os.Stdout`、`os.Stderr` | 解析子命令和选项 |
| 用 `terminal.Execute` 的返回值调用 `os.Exit` | 打开配置库、读取 kubeconfig、选择条目 |
| 保持包内只有 `main.go` | 捕获信号、常驻进程或自己运行 TUI 主循环 |

退出码由 `terminal.Execute` 映射：`0` 成功、`1` 错误、`2` 显式取消。取消和失败文案由终端层写 stderr。

## 边界与不变量

- 不在这里加初始化、日志、环境变量读取或兼容分支；路径、语言和库组装属于 `internal/terminal`。
- 标准流原样传给终端层，供交互判断、管道、重定向及子进程继承。
- `os.Exit` 是唯一副作用。退出时不会执行 `defer`，因此本包不承担清理。
- 不读取或改写 `KUBECONFIG`、`KUBENAV_HOME`、`KSWITCH_HOME` 等配置；这些值只在终端层解析。
- 不把 `main` 变成第二个用例入口；CLI 与 TUI 的行为必须继续经 `terminal` 调用同一批用例。

## 接口

| 接口 | 用途 |
| --- | --- |
| `main` | 唯一入口；调用 `terminal.Execute(args, in, out, stderr) int` |

本包没有可复用的导出 API，`cmd/kubenav` 不是 Go SDK。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增全局初始化 | 放进 `terminal` 的组装路径，不放在 `main` |
| 调整退出码或错误分流 | 先改 `terminal.Execute`，再同步契约页；`main` 保持只转发 |
| 接入另一种界面 | 在 `internal` 内实现并复用现有流，入口仍只调用 `Execute` |
| 增加构建标记或平台差异 | 只在确有平台行为差异时处理，并说明两平台验证方式 |

## 验证

- `go build ./cmd/kubenav`
- `go test ./internal/terminal`：退出码、stdout/stderr 分流和取消行为在这一层断言
- 需要真实二进制、真实 zsh 或 PTY 的脚本行为走 `tests/` 的端到端用例，不在本包加重复测试

## 相关文档

- [架构设计：包职责与依赖](../../../architecture.md#包职责与依赖)
- [架构设计：兼容契约](../../../architecture.md#兼容契约)
- [`internal/terminal`](../../terminal/README.md)
