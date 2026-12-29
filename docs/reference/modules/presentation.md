# `internal/presentation`

> 核对基准：2026-12-29 / 0.6.1 J04 通用呈现

## 职责

CLI 和全屏界面共用提示、样式角色和显示文本处理。业务字段由 [interaction](interaction.md) 提供，本地路径扫描和候选由 [ui/completion](completion.md) 管理。

## 接口与边界

- `PlainColors` 检查 `NO_COLOR` 是否存在及 `TERM` 是否为 `dumb`。`Wrap` 用 [render](render.md) 按字格折行，最小行宽为两列。
- `Role` 和 `Note` 表示语义角色和提示文本。`Bilingual` 按界面语言选择给定文案。`Display` 将控制字符和 Unicode 格式字符替换为 `�`，调用方仍须先脱敏。

## 常见改动

修改共享规则时，按[界面设计规范](../../design.md)核对 CLI 和全屏的实际输出。颜色、按键和屏幕绘制留在各入口。

## 验证

`go test ./internal/cli/... ./internal/commands/... ./internal/tui ./internal/ui/completion -count=1`
