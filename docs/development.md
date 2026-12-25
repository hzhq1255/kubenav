# KubeNav 开发手册：从源码到知识库

> 核对基准：2026-12-25 / 模块目录、命令契约与视觉基线

从[模块表](modules/README.md#模块)找实现，从[命令表](modules/README.md#子命令)查用户看到的行为。开始修改前读[架构设计](architecture.md)和[编码规则](coding-rules.md)。本机构建和依赖准备见[项目说明](../README.md#安装)与[执行指南](../tests/README.md)。

## 如何定位

一个生产 Go 包对应一个模块目录。保留 `cmd/`，去掉 `internal/` 前缀，其余层级和名称与源码一致。`commands/` 只是分组目录。没有独立源码包的业务概念不另建模块。

| 从哪里开始 | 先看哪里 | 接着看什么 |
| --- | --- | --- |
| `cmd/kubenav` | [cmd/kubenav](modules/cmd/kubenav/README.md) | [终端组装](modules/terminal/README.md) |
| `internal/commands/activation` | [commands/activation](modules/commands/activation/README.md) | [切换契约](modules/commands/activation/use.md)、[切换场景](guides/switch-scope.md) |
| `internal/terminal/selector.go` | [terminal](modules/terminal/README.md) | [选择器画面](modules/terminal/visual/selector.md)、[界面规则](design.md) |
| `kubenav backup` | [backup 命令](modules/commands/transfer/backup.md) | [transfer 用例](modules/commands/transfer/README.md)、[归档格式](modules/backup/README.md)、[存储事务](modules/library/README.md) |

旧路径 `docs/reference/modules/<包>.md` 的内容已迁入对应模块的 `README.md`；`docs/reference/cli/<命令>.md` 改由用例所属模块维护。查旧版本时在对应标签中阅读原路径。

## 内容放在哪里

- **模块入口**：`docs/modules/<模块>/README.md` 写职责、边界、不变量和测试入口，链接源码目录、模块索引和本模块的页面。简单包只维护这一页。设计或测试说明较长时再拆成 `design.md`、`testing.md`。
- **命令契约**：在所属模块内写 `<命令>.md`，包括调用方式、退出码、输出、写入和失败边界。一个命令只有一份契约。`path` 跨 `catalog` 和 `library`，契约放在 [library](modules/library/path.md)，[catalog](modules/catalog/README.md) 链接过去。`help`、`tui` 归 `terminal`。
- **视觉基线**：按渲染实现归属。共享选择器由 [terminal/visual](modules/terminal/visual/README.md) 维护，各业务入口引用同一画面。使用合成数据，保留复现命令和核对基准。
- **跨模块流程**：面向用户的步骤放[场景手册](guides/README.md)，引用命令契约。长期约束写在架构和设计规范，计划、验收证据和评审记录留在 `.agents/specs/`。

## 修改与验证

1. **查现状**。从模块 README 进入源码和测试，核对 CLI、TUI、zsh 是否共用相同路径。用临时 HOME 和合成库复现，避免接入个人环境。先写出可观察的成功结果及失败后应保留的状态。
2. **做变更**。新增生产包时按映射建立模块 README，用相对链接指向源码目录，在[模块表](modules/README.md#模块)登记。移动或删除包时同步迁移或删除对应目录，检查跨页链接、测试引用和 `tests/e2e-*.jsonl` 的 `spec.path`。
3. **同步知识**。新增命令同时登记到模块 README 和命令表。新增视觉页登记到 `visual/README.md`，模块 README 链接视觉索引。更新受影响页面的「核对基准」。涉及外部用法时核对 README、帮助、补全、Skill 和 `CHANGELOG.md`。
4. **验证**。在仓库根执行以下命令，按[测试规范](testing.md)追加受影响的检查。提交前确认新增文件已包含在变更中。

```sh
python3 .agents/skills/docs-maintenance/scripts/check_docs.py
git diff --check
make check
```

`check_docs.py` 检查源码包与模块目录、源码链接、索引、核对基准和文档内相对链接的目标文件。它不验证 Markdown 锚点、命令实际归属或描述是否准确。发现「无对应源码包」时先确认包是否改名、路径是否误带 `internal/`；发现「未登记」时按报错补上对应索引的相对链接。

## 例：修改环境选择器

从 [`use`](modules/commands/activation/use.md) 确认选择与取消的行为，再看[列宽和编号](../internal/terminal/selector_layout.go)、[屏幕绘制](../internal/terminal/selector.go)和[视觉基线](modules/terminal/visual/selector.md)。在仓库根运行：

```sh
go test ./internal/terminal -run 'Test(SelectorVisualBaseline|Picker|WidePicker|TinyPicker)' -count=1
python3 tests/e2e.py --case native-picker --case stale-global-picker --case stale-shell-picker
```

先核对焦点、默认标记、标签截断和页脚。画面变化符合设计时，才将测试输出中相应尺寸的代码块更新到视觉页，再运行同一组命令。保留颜色和交互断言；涉及机器协议时还要对照旧二进制。发版另按[发布策略](release.md#发布策略)选择门禁。
