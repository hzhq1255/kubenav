# 方案：`ls` 过滤与机器输出

## 结构

- `internal/commands/directory`：用 `Filter` 值对象承载 `Query/Group/Status/Namespace/Context/Tags`，`Apply` 统一 AND 语义；`Candidates` 复用同一逻辑。
- `internal/terminal`：`ls` 解析新增选项并构造 `directory.Filter`；`catalog_output.go` 负责机器字段投影和 JSON/YAML 编码。
- 人读列表仍由 `catalog_list.go` 渲染；`table` 默认路径不变。

## 筛选语义

- `--group`、`--namespace`、`--context`、`--status` 为单个精确值，忽略大小写。
- `--tag` 可重复；每个值按逗号拆分，所有标签都必须存在，忽略大小写。
- `--status` 继续使用语言层规范化，中文标签和旧值 `服务可用` 仍可用。
- 所有条件与 `QUERY` 的模糊匹配按 AND 组合。

## 机器输出

- `-o/--output` 取值 `table`、`json`、`yaml`，默认 `table`。
- 顶层为条目数组，保持 `Catalog` 的名称排序。
- JSON 使用固定字段顺序和 2 空格缩进，关闭 HTML 转义；YAML 使用 `sigs.k8s.io/yaml`，字段顺序不构成契约。
- 空结果编码为 `[]`；机器模式不输出人类提示、颜色或表格。
- `status` 使用存储层英文规范值；`probe` 保留上次探测的状态、版本和 UTC RFC3339Nano 时间。
- `globalDefault` 来自全局软链目标，不代表当前 shell 的 `KUBECONFIG`。
- `namespace` 为生效值，`namespaceImplicit` 标记未显式设置时的默认值。

## 兼容性

- 新选项是加法，`ls` 默认输出不变。
- `__command_metadata flags ls` 增加新选项；`__complete`、`current` 和 `-e` 载荷不变。
- 新增 `sigs.k8s.io/yaml` 直接依赖，版本锁定在 `go.mod`。

## 验证

- 单测覆盖筛选组合、JSON/YAML 字段、空结果、非法格式和全局默认标记。
- 机器字节测试更新 `ls` 选项列表；其余协议断言保持原字节。
- `gofmt`、`go vet ./...`、`go test ./...`、`go test -race ./...`、zsh 测试和文档检查。
