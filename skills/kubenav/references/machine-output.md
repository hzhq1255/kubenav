# 机器可读输出

从 0.5 起，用对应命令单独加 `--schema` 导出本机版本的 JSON Schema Draft 2020-12，如 `kubenav show --schema`。不传目标、筛选或 `-o`，不会打开配置库或探测集群。用它校验 JSON 或解码后的 YAML。允许为 `null` 不等于可省略字段。

先检查退出码。脚本使用 `ls`、`show`、`current` 和 0.5 起的 `probe` 的 `-o json` 或 `-o yaml`，不要解析默认人读表格或 `probe` 的文本。

写入失败时丢弃截断的 JSON/YAML、`path` 路径或 `current --get-*` 单值。`probe` 可能已经写入历史；只有确认输出完整且能解析时，才按目标读取非零退出时的结果。

- `kubenav probe [NAME|ID] -o json` 或 `kubenav probe --all -o yaml`：指定目标只用完整 ID 或唯一精确名称。按 ID 读取结果数组；库外和独立副本的 `id` 为 `null`。非零退出仍可能有已完成行，先检查 stdout 是否为空，另查 stderr。`success` 不是授权证明；分开核对 `service`、`authentication`。
- `kubenav __complete`：交替输出 `ID` 和名称，每个条目一对，按 ID 升序排列。与 `ls` 的名称排序不同。
- `kubenav current --prompt`：显示名称、context、namespace 各一行。
- `kubenav current --get-config-name|--get-context|--get-user|--get-cluster|--get-namespace`：输出单个值（namespace 为空时回退到 `default`）。适合提示符和脚本。
- `kubenav ls -o json|yaml`：按名称排序的条目数组，包含稳定 ID、context、分组、标签、命名空间（含 `namespaceImplicit`）、API 地址、来源、探测历史、`globalDefault` 和生效 `status`。筛选条件（`--group`、`--tag`、`--namespace`、`--context`、`--status` 和 `QUERY`）先应用，空结果为 `[]`。字段契约见 `docs/reference/cli/ls.md`。
- `kubenav __command_metadata commands|flags CMD`：静态补全元数据。

`show NAME|ID -o json|yaml` 返回 `ls` 的单条对象，只接受精确目标。`current -o json|yaml` 用 `scope` 判断作用域，以 `effective` 和 `configPaths` 确认实际环境，`entry` 与 `globalDefault` 可分别为 null。`path` 原样输出非空 `KUBECONFIG` 或默认入口，指定目标时只查受管路径，不验证 YAML。查询失败无数据输出。
