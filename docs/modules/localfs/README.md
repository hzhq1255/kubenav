# `internal/localfs`

> 核对基准：2026-12-23 / 0.5.0 V02

[源码](../../../internal/localfs) · [模块索引](../README.md)

文件系统基础操作，供导入、备份、恢复和全局切换复用。

## 职责

| 负责 | 不负责 |
| --- | --- |
| `Absolute` 展开 `~/` 并把用户输入转成绝对路径 | 解析软链接、逐段清理 `..` 或读取文件 |
| `ResolveDir` 核实原路径可达，再解析软链并比较目录身份 | 选择来源、决定是否覆盖或解析末级文件 |
| `SyncDirectory` 对目录项执行 `fsync` | 创建、删除或重命名目录；判断权限和业务条件 |

## 边界与不变量

- `Absolute` 只展开 `~/`，家目录由调用方提供。相对路径补当前工作目录，单独的 `~` 和 `~user` 不展开。保留 `..` 供文件系统逐段解析，不读取配置或解析软链。
- `SyncDirectory` 需要真实目录路径，使用 `O_DIRECTORY|O_NONBLOCK` 打开后 `Sync`。错误原样返回，`ENOENT` 是否可忽略由调用方决定。
- 不拥有归档格式、库布局或锁；这些分别属于 `internal/backup` 和 `internal/library`。
- 不依赖任何业务包，新增函数也应保持这一方向。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Absolute(home, path string) (string, error)` | 展开 `~/` 并返回绝对路径；用于 CLI 输入和恢复目标 |
| `ResolveDir(dir string) (string, error)` | 返回已存在的实际目录路径；原路径不可达或解析后目录身份不一致时报错 |
| `SyncDirectory(path string) error` | 持久化目录项；用于备份输出和默认软链接更新后的目录同步 |

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增通用文件操作 | 先确认有多个调用方；单处使用的逻辑留在所属用例包 |
| 扩展 `Absolute` | 说明新语义与现有路径兼容性的关系，不用它替代打开输入时的解析 |
| 支持其他平台 | 当前依赖 Unix 目录同步语义；先定义不支持平台的失败方式 |

## 验证

- `go test ./internal/localfs`：当前无专属测试，主要保证包可编译
- 实际行为由调用方测试覆盖：`go test ./internal/backup ./internal/commands/transfer ./internal/commands/activation`
- 涉及跨目录发布时，在临时目录验证目标已存在、父目录缺失和 `ENOENT` 容忍路径

## 相关文档

- [架构设计：包职责与依赖](../../architecture.md#包职责与依赖)
- [架构设计：已知实现差距](../../architecture.md#已知实现差距)
- [`internal/library`](../library/README.md)
- [`internal/backup`](../backup/README.md)
