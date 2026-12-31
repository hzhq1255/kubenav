# `internal/presentation`

> 核对基准：2026-12-31 / 0.7.0 Aurora 共用规则

## 职责

CLI 和全屏界面共用提示、样式角色和显示文本处理。业务字段由 [interaction](interaction.md) 提供，本地路径扫描和候选由 [ui/completion](completion.md) 管理。

## 接口与边界

`FrameWidth` 按窗口宽度分配居中区域，`ColumnSpace` 分配宽屏列间余量。`SearchEdges`、`Rule` 和 `StatusColor` 统一环境选择器和目录的搜索框边线、渐变与状态色。

`ClipNames` 对净化后的不同名称先尾截，发生冲突时再中截。调用方复查冲突、添加序号，并在调用 `Highlight` 前剥离人工编号。`Highlight` 将原字段的命中映射到可见字素，包括中截后保留的名称和 API 来源后缀。调用方负责脱敏、选择匹配方式和转义；这些函数不决定条目是否进入候选。

- `PlainColors` 检查 `NO_COLOR` 是否存在及 `TERM` 是否为 `dumb`。`Wrap` 用 [render](render.md) 按字格折行，最小行宽为两列。
- `Role` 和 `Note` 表示语义角色和提示文本。调用方通过 [i18n](i18n.md) 选择译文。`Display` 将控制字符和 Unicode 格式字符替换为 `�`，调用方仍须先脱敏。

## 常见改动

修改共享规则时，按[界面设计规范](../../design.md)核对 CLI 和全屏的实际输出。颜色、按键和屏幕绘制留在各入口。

## 验证

`go test ./internal/cli/... ./internal/commands/... ./internal/tui ./internal/ui/completion -count=1`
