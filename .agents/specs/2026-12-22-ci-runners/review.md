# 0.4.4 CI 运行环境评审

2026-12-22，基线 `v0.4.3`（`653f96f`）。评审范围：`.github/workflows/ci.yml`、测试和发布规范、路线图及更新日志。

## 范围与取舍

`v0.4.3` 的 [PR 首次检查](https://github.com/hzhq1255/kubenav/actions/runs/51017995754) 因 GitHub 托管的 macOS ARM64 Runner 容量不足被取消，未执行测试步骤。该版本在原四平台验证全部完成后发布。本补丁仅调整后续 CI。

- `packages` 仍使用 `tests/package.sh` 交叉构建四份归档；`verify` 在 Ubuntu amd64 下载并解包，逐份检查执行位及 Go 目标系统与架构，再用 Linux amd64 包执行 `tests/shell.zsh`。
- `make test`、`make race`、安全扫描、完整 E2E、历史兼容、覆盖率和性能检查保留。未扩大权限、增加外部依赖或改动标签发布工作流。
- 参照[架构兼容契约](../../../docs/architecture.md#兼容契约)与[测试规范](../../../docs/testing.md)，构建检查不能证明其他三种平台的运行行为，平台特有变更按风险补测。支持的平台、命令、数据和机器协议未变。
- 已同步 `docs/architecture.md`、`docs/testing.md`、`docs/release.md`、`docs/roadmap.md`、`README.md` 和 `tests/README.md`。用户安装、操作流程和代理判断条件未变，`skills/kubenav/` 无需调整。L1/L2 通过；不分发 Skill，未运行 L3/L4。

## 验证

`make check`、`git diff --check` 与 Skill 数据集检查退出 0。用 Ruby YAML 解析工作流并提取 `verify` 的归档检查，在临时目录使用 `bash -eo pipefail` 执行：主线批次 `51030181040` 四份归档退出 0，用 Linux amd64 替换 arm64 归档后退出 1。`git diff --exit-code v0.4.3` 限定产品源码、依赖、插件、打包脚本和发布工作流时退出 0。

独立审阅在 `3f2f2ab` 发现 P1：`README.md:163` 和 `tests/README.md:62` 仍要求已取消的 macOS CI，与发布门禁冲突。两处已改为四平台交叉构建和归档检查、Linux amd64 实跑。复核结论：通过，P0/P1 为 0。实际 Linux 运行结果和发布产物以最终候选的主线 CI 与 Release 验收为准。
