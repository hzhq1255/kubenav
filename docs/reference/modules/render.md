# `internal/common/render`

> 核对基准：2026-12-29 / 0.6.0 E1 命令根入口

## 职责

为 CLI 和全屏界面提供纯文本字格计量、折行与裁剪。调用方负责去除样式、处理控制字符和分配列宽。

## 边界与不变量

按字素簇处理中文、组合字符和宽字符。折行时即使首个字素超过剩余宽度，也取出完整字素以保证后续处理能前进。机器数据不经此包排版。

仅当整串由可打印 ASCII 和基本汉字（U+4E00–U+9FFF）组成时，按每字 1 格和 2 格直接计宽。含其他字符时对整串按字素计量。只有纯可打印 ASCII 可按字节裁剪。升级字素库时用 `TestSimpleCellWidth` 和 `TestClipMatchesGraphemeBoundaries` 核对。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Width` | 返回文本占用的显示列数 |
| `Split`、`SplitLine` | 返回一行和剩余文本；默认优先按空白折行，`wordWrap=false` 时原样保留空白 |
| `Clip` | 尾部或中间裁剪；非正宽度返回空串，省略符放不下时用点号填充 |

## 常见改动

新增列时由布局调用方决定优先级、空值和省略符。中英文实际界面、焦点和禁色快照跟随具体渲染组件。

## 验证

`go test ./internal/common/render ./internal/commands -run 'Cell|Clip|Width|Layout|Picker' -count=1`

## 相关文档

[终端界面设计规范](../../design.md) · [命令根包](commands.md)
