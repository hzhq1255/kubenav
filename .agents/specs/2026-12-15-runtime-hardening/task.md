# 任务：运行时加固与知识库一致性

- [x] 汇总插件、二进制、技能/文档、测试/发布问题
- [x] 完成 SemVer 逐项分类（见 [Plan](plan.md)）
- [x] 0.3.1 patch：A1 插件输出校验
- [x] 0.4.0：A2 转入[会话工作项](../2026-12-16-session-scope/task.md)：插件提供补全和 `kn` 快捷切换，移除 `-e` / `--env`、旧包装协议和 kube-ps1 集成。
- [x] 0.3.1 patch：A3 提示符失败诊断
- [x] 0.3.1 patch：A4 `KUBE_PS1_*` 停止 export
- [x] 0.3.1 patch：A5 提示符性能
- [x] 0.3.1 patch：A6 钩子顺序观察/记录
- [x] 0.3.1 patch：B1 `current` 人读语义
- [x] 0.3.1：取消 B2 跨轮缓存，每轮 `precmd` 仅取一次
- [x] 0.3.1 patch：B3a 子命令帮助
- [x] 0.3.1 patch：B4 `-e` 两种形态文档
- [x] 0.3.1 patch：B5 选择器 P3 收尾（代码已有 Tab/`?`/`Ctrl-U`/`#序号`/回退安全，补文档与测试核对）
- [x] 0.3.1 patch：B6 TUI 旧适配清理（删除未接入的 `tuiAdapter`/盒框表格死代码）
- [x] 0.3.1 patch：C1/C2/C3a/C5 技能与文档同步
- [ ] C6：已迁移中央仓库评测流程并运行五题双版本探索回归；正式 L3 需逐题隔离并确认模型变体，见 [评测记录](../../../skills/kubenav/evals/RESULTS.md)
- [x] 0.3.1 patch：D1 发布 diff 报告脚本（`release_diff.py`）
- [x] 0.3.1 patch：D2 tmux E2E 门禁（CI 新增 `e2e` job）
- [x] 0.3.1 patch：D3 docs-maintenance 发布 diff 复核（脚本 + 说明）
- [x] 0.3.1 发布前：全量 Go/race/zsh/tmux E2E/文档/边界检查
- [ ] 0.3.1 发布：已准备版本日志，按 `dev` → `main` PR、远端 CI、发布复核和附注标签流程推进
- 已取消：A7 `--unset` 及配套文档 C3b；独立会话用 `exit` 返回父 Shell，见[决策记录](../2026-12-16-session-scope/plan.md)。
- [ ] 0.4.0：B3b 放宽选项顺序（兼容评估后）
- [ ] 0.4.0：B7 `show -o json/yaml`
- [ ] 0.4.0：B8 `ls` 机器输出形状评估
- [ ] 0.5.0：B9 受管 YAML 修复与路径解析

## 验证记录

2026-12-15 在 `fix/runtime-hardening` 工作区实际运行：

- `gofmt -l cmd internal`：无输出。
- `go vet ./...`：通过。
- `go test ./...`：全部包通过。
- `go test -race ./...`：全部包通过。
- `zsh -n kubenav.plugin.zsh`、`zsh -n tests/shell.zsh`：通过。
- `zsh -f tests/shell.zsh <built-binary>`：分别配合 `v0.3.0` 和当前二进制通过，含异常路径、旧插件、单次读取、同路径更新、失败恢复和子进程作用域。
- `python3 tests/e2e.py --binary … --baseline …`：以 `git archive v0.3.0` 构建旧二进制，10/10 通过（含 `historical-cli-protocol`），批次 `batch-20261215T151607Z-psgy_4h0`。
- `python3 .agents/skills/docs-maintenance/scripts/check_docs.py`：`OK 36 个文档`。
- `python3 .agents/skills/architecture-review/scripts/check_boundaries.py`：`OK 13 个包`。

远端 CI 和发布未执行。
