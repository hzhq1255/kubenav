# `internal/ui/completion`

> 核对基准：2026-12-29 / 0.6.1 J04 本地路径补全

## 职责

[CLI 控制台](cli-console.md)和[全屏界面](tui.md)共用本地路径扫描和补全反馈。按键、焦点、粘贴与候选绘制由各入口处理。SSH 来源不触发本地补全。

## 接口与边界

- `Feedback` 使用 [presentation](presentation.md) 的提示和样式角色；`SafePathText` 拒绝无效 UTF-8 及显示时会被替换的字符。
- `LocalPathCompleter()` 返回两个界面共用的补全器。`Start` 取得扫描名额后异步枚举目录；名额被占用时返回非活动请求，界面提示稍后重试。
- `PathRequest.Active` 表示仍在等待取走结果或取消。`Take` 非阻塞，`Discard` 丢弃请求。已开始的慢目录调用返回前仍占用名额，取消无需等待该调用结束。
- `ScanLocalPath` 只展开开头的 `~/`，保留软链后的 `..`。隐藏文件只匹配点号开头的前缀。候选最多显示 16 项，公共前缀计算包含未展示的匹配项。`PathCandidateLines` 用引号标示文件名边界并按字素折行。

## 常见改动

修改扫描或提示时，同时核对 CLI 和全屏的取消、输入保留、候选滚动及慢目录响应。补全只枚举路径；提交后的文件内容由[导入用例](importing.md)读取。

## 验证

`go test -race ./internal/ui/completion ./internal/cli/console ./internal/tui -run 'Path|Completion' -count=1`

## 相关文档

[命令根包](commands.md) · [字格与折行](render.md) · [界面设计规范](../../design.md)
