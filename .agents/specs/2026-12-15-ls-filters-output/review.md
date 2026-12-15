# `ls` 过滤与机器输出 架构评审

- 评审范围：工作区（`2026-12-15-ls-filters-output`，基于 `main@018f677`）
- 评审时间：2026-12-15
- 结论：通过（P0/P1 为 0，P2/P3 记录后处理）

## 变更概览

| 项 | 内容 |
| --- | --- |
| 涉及包 | `internal/commands/directory`、`internal/terminal` |
| 受影响入口 | `ls`；TUI 和选择器复用同一筛选逻辑 |
| 新增文件 | `terminal/catalog_output.go`、对应测试、规格记录 |
| 依赖或格式变化 | 新增 `sigs.k8s.io/yaml` 直接依赖；无库格式、备份 v1 或旧机器协议变化 |

## 结论摘要

| 级别 | 数量 | 是否阻断 |
| --- | --- | --- |
| P0 | 0 | 否 |
| P1 | 0 | 否 |
| P2 | 2 | 否 |
| P3 | 1 | 否 |

## 发现

### P2 机器字段需要长期维护

- 位置：`internal/terminal/catalog_output.go` 的 `catalogMachineEntry`
- 事实：机器字段是 `directory.Item` 的独立投影，而不是直接序列化领域结构。
- 影响：新增条目字段时需要同步更新投影、文档和测试，否则机器输出会落后。
- 修复方向：后续在 `directory.Item` 增加稳定字段时，把“是否进入 `ls -o`”作为契约评审的一部分；当前投影是有意隔离，避免领域结构变化直接破坏脚本。

### P2 顶层数组的扩展空间有限

- 位置：`catalog_output.go` 的 `writeCatalogMachine`
- 事实：JSON/YAML 顶层是数组，便于 `jq '.[]'`/`yq`，但未来无法在不破坏兼容性的前提下加入顶层元数据。
- 影响：当前只输出条目，没有需要顶层扩展的需求。
- 修复方向：如将来需要分页或 schema 版本，新增 `-o json-v2` 或独立命令，不改变现有数组形状。

### P3 YAML 字段顺序由编码器决定

- 位置：`catalog_output.go` 的 `yaml.Marshal`
- 事实：YAML 输出字段按编码器排序，与 JSON 的固定结构体顺序不同。
- 影响：人读时顺序不同，但字段名和值一致；契约已声明字段顺序不构成契约。
- 修复方向：如需要严格顺序，后续改用有序 YAML 编码；当前不影响脚本。

## 已核对且通过

- 依赖方向：`check_boundaries.py` 通过（13 个包）；YAML 编码只在 `terminal` 层。
- 职责归属：筛选条件在 `directory.Filter`，机器字段投影和编码在 `terminal`；业务包不依赖终端。
- 兼容性：`ls` 默认 `table` 输出不变；`__complete`、`current` 和 `-e` 载荷未改动；`__command_metadata flags ls` 只增加新选项。
- 只读性：`ls -o` 继续通过 `directory.Catalog` 读取，不探测、不写库。
- 空结果：空库和零匹配输出 `[]`，不混入提示文字。
- 验证：`gofmt`、`go vet ./...`、`go test ./...`、`go test -race ./...`、zsh 测试、tmux E2E 8/8（`historical-cli-protocol` 因未提供基线跳过）通过；`check_docs.py` 通过。

## 未验证与假设

- 未用真实 `yq` 对 YAML 做额外格式检查；使用 `sigs.k8s.io/yaml` 反序列化与 JSON 结果逐字段比较。
- 未连接真实内部集群；`ls` 本身不访问集群。
- 未在真实 PTY 上逐像素检查 `ls -o`；机器输出不依赖 TTY 宽度或颜色。

## 提交建议

- 可提交；P2/P3 记录为后续维护项。当前工作区未提交，提交前需确认提交范围和授权。
