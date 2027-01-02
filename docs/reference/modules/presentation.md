# `internal/presentation`

> 核对基准：2027-01-01 / 0.7.1 共享呈现

## 职责

CLI 和全屏界面共用提示、样式角色和显示文本处理。业务字段由 [interaction](interaction.md) 提供，本地路径扫描和候选由 [ui/completion](completion.md) 管理。

## 接口与边界

`FrameWidth` 按窗口宽度分配居中区域，`ColumnSpace` 分配宽屏列间余量。`SearchEdges`、`Rule` 和 `StatusColor` 统一环境选择器和目录的搜索框边线、渐变与状态色。

`ClipNames` 对净化后的不同名称先尾截，发生冲突时再中截。`ResolveNameConflicts` 反复检查编号与原名是否相撞，`NumberedName` 为稳定序号预留宽度。入口提供可见冲突键及原始顺序，操作目标始终按 ID 绑定。

`Highlight` 只把[环境搜索](environment.md)产生的原文命中位置映射到可见字素；调用方剥离人工编号，负责脱敏和转义。`TitlePrefix`、`LabelRule` 统一标题与分隔线，`ListPadding` 按初始目录高度和当前内容高度分配上下留白。

- `PlainColors` 检查 `NO_COLOR` 是否存在及 `TERM` 是否为 `dumb`。`Wrap` 用 [render](render.md) 按字格折行，最小行宽为两列。
- `Role` 和 `Note` 表示语义角色和提示文本。调用方通过 [i18n](i18n.md) 选择译文。`Display` 将控制字符和 Unicode 格式字符替换为 `�`，调用方仍须先脱敏。

## 常见改动

修改共享规则时，按[界面设计规范](../../design.md)核对 CLI 和全屏的实际输出。颜色、按键和屏幕绘制留在各入口。

## 验证

`go test ./internal/cli/... ./internal/commands/... ./internal/tui ./internal/ui/completion -count=1`
