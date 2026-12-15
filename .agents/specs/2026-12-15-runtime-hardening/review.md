# 运行时加固与知识库一致性 架构评审

- 评审范围：`main@0678c45` 工作区（`fix/runtime-hardening` 未提交改动）
- 评审时间：2026-12-15
- 结论：有条件通过（仅 P2/P3，无 P0/P1）

## 变更概览

| 项 | 内容 |
| --- | --- |
| 涉及包 | `internal/terminal`、`internal/commands/activation`（只读）、zsh 插件、测试、文档、CI |
| 受影响入口 | CLI 人读输出、`help` 子命令帮助、zsh `-e`/提示符、CI |
| 新增文件 | `.agents/skills/docs-maintenance/scripts/release_diff.py` |
| 依赖或格式变化 | 无；库格式、备份 v1、`__complete`、`current --prompt`、`--get-*`、`-e` 字节协议不变 |

## 结论摘要

| 级别 | 数量 | 是否阻断 |
| --- | --- | --- |
| P0 | 0 | 否 |
| P1 | 0 | 否 |
| P2 | 1 | 否 |
| P3 | 1 | 否 |

建议提交：patch 只做修复、性能、内部重构和文档，未新增 CLI 选项或机器输出模式。

## 发现

### P2 `current` 人读详情新增探测字段

- 位置：`internal/terminal/switch.go:169`
- 事实：受管条目有探测历史时，人读详情追加 `上次探测`、`上次探测版本`、`上次探测时间`。
- 依据：`docs/architecture.md#兼容契约` 只把机器协议列为稳定契约；人读字段可修正误导。
- 影响：脚本若解析人读字段会看到新行；`--prompt`/`--get-*` 未变。
- 修复方向：已在 `docs/reference/cli/current.md` 与 `skills/kubenav` 说明，并注明是历史记录。

### P3 子命令帮助只支持 `help COMMAND`

- 位置：`internal/terminal/cli.go:42`
- 事实：只有 `kubenav help COMMAND` 解析子命令帮助；`COMMAND --help` 仍按既有语义（名称/参数错误）处理。
- 依据：`docs/reference/cli/help.md` 与 B3b 兼容评估，宽松选项顺序留 0.4。
- 影响：用户需要记住 `help` 形式；不改变现有合法调用。
- 修复方向：已写入契约页；放宽选项顺序进入 0.4。

## 已核对且通过

- 依赖方向：`check_boundaries.py` 通过（13 个包）。
- 职责归属：删除的 `tuiAdapter`/`writeProbeTable`/`writeBoxTable` 均为未接入死代码，未新增跨层调用。
- 用例复用：`current`/`help`/`edit` 仍走单一 CLI 路径；TUI 走自身弹窗，不受影响。
- 写入与锁：`ShellPath` 在库事务内校验路径可表示为单个 `KUBECONFIG` 项；插件只读该路径并 `export`，不写库。
- 兼容性：`current --prompt`、`--get-*`、`-e` 直接/包装输出字节不变（`machine_bytes_test.go` 通过）。
- 入口完整性：CLI、zsh 插件、README、`docs/reference`、`skills/kubenav` 同步；CI 新增 tmux E2E。
- 提示符：按 `docs/architecture.md#兼容契约` 保留钩子及旧回调。每轮重新读取，错误只标记连续失败，不缓存配置。移除集成在 0.4.0 另行验收。
- 验证证据：`gofmt`、`go vet`、`go test`、`go test -race`、`zsh -f tests/shell.zsh` 通过。`tests/e2e.py` 用 `v0.3.0` 标签构建基线，10 项全部通过。

## 未验证与假设

- 未运行：真实集群切换（只读合成库和回环 API）。
- 未运行远端 CI 和用户实际安装的 kube-ps1；共存测试使用模拟钩子。

## 提交建议

- 可提交：P0/P1 为 0，P2/P3 已记录并同步文档。
