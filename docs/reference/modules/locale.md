# `internal/common/locale`

> 核对基准：2026-12-29 / 0.6.1 J08 探测状态筛选与展示

## 职责

CLI 和全屏界面共享语言选择与人读翻译。[settings](settings.md) 读取偏好并调用 `Select`，[命令根包](commands.md) 决定何时加载并选择输出流。

## 边界与不变量

- `Select("auto")` 依次取 `LC_ALL`、`LC_MESSAGES`、`LANG` 中首个非空值，中文环境选简体中文，其余选英语。显式指定不支持的语言会返回错误。
- 先翻译模板再填入用户数据。名称、路径、命令、机器字段和持久化状态保留原值。
- 调用方先选择可公开的固定诊断。`Localize` 会保留未识别的错误文案，不能用于清除凭据或路径。
- 探测状态的完整译文保留在翻译表。筛选候选、旧中文别名和表格短标签见 [interaction](interaction.md)，整体判定见 [probe](probe.md)。

## 接口

| 接口 | 用途 |
| --- | --- |
| `Language.Text`、`Dependencies` | 翻译固定文案、依赖名称和列表分隔符 |
| `WithMessage`、`Language.Localize` | 指定展示文案或翻译错误，保留原始错误链 |

## 常见改动

新增文案时检查英文模板、中文译文、格式占位符及缺少翻译时的英文回退。语言切换不改变机器输出。

## 验证

`go test ./internal/common/locale ./internal/interaction ./internal/commands -run 'Language|Translation|Chinese|ProbeDiagnostic|ProbeStatus' -count=1`

## 相关文档

[终端界面设计规范](../../design.md)
