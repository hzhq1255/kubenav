# 配置目录与语言偏好

> 核对基准：2026-12-28 / 0.6.0 E1v 配置目录与活动库路径

`settings.ResolvePaths` 先取得用户主目录，失败时直接返回错误。配置目录为 `$XDG_CONFIG_HOME/kswitch`，变量为空时使用 `$HOME/.config/kswitch`。活动库依次使用首个非空的 `KUBENAV_HOME`、`KSWITCH_HOME`，两者都为空时使用配置目录。相对路径按当前工作目录转为绝对路径。解析过程不创建目录或文件。

[终端](terminal.md)决定何时加载偏好，并把配置目录传给 `settings.LoadLanguage`。默认文件为 `~/.config/kswitch/config.json`；设置 `XDG_CONFIG_HOME` 时使用其下的 `kswitch/config.json`。`KUBENAV_HOME` 和 `KSWITCH_HOME` 只影响活动库。

## 读取和首次初始化

- 配置目录本身不能是软链。文件必须是普通文件，读取时不跟随文件软链，最多接受 64 KiB。
- 文件不存在时，使用[存储模块](storage.md)的配置目录锁与恢复操作互斥。在锁内重新读取，仍不存在才写入默认 `zh-CN`。先写完并同步临时文件，再通过硬链接发布，保留已存在的文件，最后同步目录并重新读取。新文件权限为 `0600`。
- JSON 必须是对象，缺少 `language` 时默认 `zh-CN`。语言值交给 [locale](locale.md) 解析。已有文件只读，未知字段原样保留；读取、解析或语言校验失败时返回错误。
- 语言偏好不纳入整库备份，恢复时保留目标目录已有偏好。机器字段与离线请求的读取例外见[终端入口](terminal.md)。

## 验证

`go test -race ./internal/settings ./internal/terminal -run 'ResolvePaths|Settings|Language|LibraryRoot|Backup|Restore|ShellData'` 覆盖路径优先级、相对目录、文件边界、并发初始化、配置目录与活动库分离、偏好保留和跳过加载的入口。
