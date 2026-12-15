# 任务：直接选择器目标安全修复

- [x] 全屏选择器按最终可见内容检测截断碰撞并加稳定编号
- [x] 60/80/120 列摘要与 `Tab` 完整详情
- [x] 配置无效短状态
- [x] 编号回退只接受当前显示项，零匹配拒绝旧编号
- [x] 全屏与回退共用交互搜索字段
- [x] 搜索/帮助/空结果/过小终端状态
- [x] 回归测试、README、`use`/`show` 契约、CHANGELOG
- [x] 全量验证与架构评审

## 验证记录

- `gofmt`：无待格式化文件。
- `go vet ./...`：通过。
- `go test ./... -count=1`：全部包通过。
- `go test -race ./...`：全部包通过。
- 选择器相关用例 `-count=5`：通过。
- `zsh -f tests/shell.zsh <binary>`：PASS。
- `python3 tests/e2e.py --binary <binary>`：8 项通过；`historical-cli-protocol` 因未提供基线跳过。
- `check_docs.py`：`OK 34 个文档`。
- `check_boundaries.py`：`OK 13 个包`。
- 已提交并通过 PR #11 合入 `main`，发布为 `v0.3.0`。
