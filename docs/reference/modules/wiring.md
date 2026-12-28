# `internal/wiring`

> 核对基准：2026-12-29 / 0.6.0 E1 命令根入口

`New(home, root)` 接收 [settings](settings.md) 解析的用户主目录和活动库路径，调用 [storage.New](storage.md) 校验库路径，并设置 [backup.MigrationBackup](backup.md) 回调。组装时不创建库目录、数据库或锁，不执行迁移。库路径无效时直接返回错误。

`Bind` 使用已有库及其迁移策略。它读取 `KUBENAV_SESSION` 和 `KUBECONFIG`，构造共享的 [activation.Runtime](activation.md)。会话标记未设置时 `Local` 为假；设置为空时保留本地会话标志，传入无效标记，让作用域校验报冲突。

`Services` 提供运行时、条目查询、目录、导入、修复、探测和备份恢复能力。[终端入口](commands.md) 按需绑定到命令和全屏界面。子命令不接收整个 `Services`，不依赖组装包或存储。

## 验证

`go test -race ./internal/wiring ./internal/commands -run 'TestNew|Session|Migration|Legacy|Backup|Restore'` 核对无效路径、会话标记、组装副作用、旧库和备份恢复。
