# `internal/presentation`

> 核对基准：2026-12-29 / 0.6.0 E1 命令根入口

## 职责

CLI 和全屏界面共用提示、显示文本处理和本地路径补全。各界面自行读取按键、选择颜色和绘制候选。

## 接口与边界

- `PlainColors` 检查 `NO_COLOR` 是否存在及 `TERM` 是否为 `dumb`。`Wrap` 用 [render](render.md) 按字格折行，最小行宽为两列。业务字段由 [interaction](interaction.md) 提供。
- `Role` 和 `Note` 表示语义角色和提示文本。`Bilingual` 按界面语言选择给定文案。`Display` 将控制字符和 Unicode 格式字符替换为 `�`，调用方仍须先脱敏。
- `LocalPathCompleter()` 返回两个界面共用的补全器。`Start` 取得扫描名额后异步枚举目录；名额被占用时返回非活动请求，界面提示稍后重试。
- `PathRequest.Active` 表示仍在等待取走结果或取消。`Take` 非阻塞，`Discard` 丢弃请求。已开始的慢目录调用返回前仍占用名额，取消无需等待该调用结束。
- `ScanLocalPath` 只展开开头的 `~/`，保留软链后的 `..`。隐藏文件只匹配点号开头的前缀。候选最多显示 16 项，公共前缀计算包含未展示的匹配项。`PathCandidateLines` 用引号标示文件名边界并按字素折行。

## 常见改动

修改扫描或提示时，同时核对 CLI 和全屏的取消、输入保留、候选滚动及慢目录响应。补全只枚举路径；提交后的文件内容由[导入用例](importing.md)读取。

## 验证

`go test -race ./internal/presentation ./internal/commands ./internal/tui -run 'SharedPath|LocalImportPath|CLIImportPath' -count=1`

## 相关文档

[命令根包](commands.md) · [字格与折行](render.md) · [界面设计规范](../../design.md)
