# `ls` 过滤与机器输出

- ID：`2026-12-15-ls-filters-output`
- 状态：completed（v0.3.0）
- 需求记录日期：2026-12-15。
- 关联：[Plan](plan.md)、[Task](task.md)、[`ls` 契约](../../../docs/modules/commands/directory/ls.md)。

## 事实、现象与影响

- `ls` 已有模糊搜索、`--group` 和 `--status`，但无法直接按标签、命名空间或 context 精确筛选。
- `ls` 只有人读列表，脚本需要解析表格或退回到 `__complete` 获取成对字段，无法稳定取得命名空间、来源、探测历史和全局默认标记。
- 自动化场景需要与 `helm`、`kubectl` 类似的 `-o json|yaml` 输出，并保证空结果仍是合法结构化数据。

## 期望行为

- 增加精确筛选：`--tag`（可重复、逗号分隔 AND）、`--namespace`、`--context`，与既有 `--group`、`--status`、`QUERY` 按 AND 组合。
- 增加 `-o, --output table|json|yaml`，默认 `table`。
- JSON/YAML 顶层为按名称排序的条目数组，字段稳定、空数组编码为 `[]`；空库和零匹配不混入提示文字。
- 机器字段包含稳定 ID、context、分组、标签、描述、API Server、集群/用户引用、生效命名空间和 `namespaceImplicit`、全局默认标记、生效状态、配置路径、导入来源、探测历史和外部依赖。
- 不改变 `table` 的人读布局、只读语义和现有退出码；不支持的输出格式返回参数错误。
- 更新 `ls` 契约、README、技能说明和 `CHANGELOG.md` 的 `[Unreleased]`。

## 非目标

- 不为 `show`、`probe` 等其他命令增加 `-o`。
- 不改变 `__complete`、`current --prompt`、`current --get-*` 的机器协议。
- 不引入 label selector 语法（`key=value`）或服务端查询。
- 不改变库格式、探测历史存储或 TUI 筛选交互。

## 验收

- 筛选条件可单独和组合使用；标签支持重复和逗号分隔，全部匹配才保留。
- `ls -o json`、`ls -o yaml` 可被标准解析器读取，空结果为 `[]`，字段与契约页一致。
- `ls` 默认输出和 `NO_COLOR`/非 TTY 行为不变。
- 机器元数据包含新选项，`__complete` 等旧协议字节不变。
- `go vet ./...`、`go test ./...`、竞态测试和文档检查通过。
