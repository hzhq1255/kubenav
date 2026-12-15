# 任务：`ls` 过滤与机器输出

- [x] `directory.Filter` 值对象与 AND 筛选语义
- [x] `ls --tag`、`--namespace`、`--context` 选项与帮助文案
- [x] `ls -o/--output table|json|yaml`
- [x] JSON/YAML 字段投影与空结果
- [x] 单元测试、机器元数据和本地化
- [x] 更新 `docs/reference/cli/ls.md`、README、技能说明和 CHANGELOG
- [x] 全量验证与架构评审

## 验证记录

- `gofmt`：无待格式化文件。
- `go vet ./...`：通过。
- `go test ./... -count=1`：全部包通过。
- `go test -race ./...`：全部包通过。
- `zsh -f tests/shell.zsh <binary>`：PASS。
- `python3 tests/e2e.py --binary <binary>`：8 项通过；`historical-cli-protocol` 因未提供 `--baseline` 跳过。
- `check_docs.py`：`OK 34 个文档`。
- `check_boundaries.py`：`OK 13 个包`。
- 架构评审：P0/P1 为 0，见 [review.md](review.md)。
- 已提交并通过 PR #11 合入 `main`，发布为 `v0.3.0`。
