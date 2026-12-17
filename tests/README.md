# tmux 端到端验收

从仓库根目录运行：

```sh
python3 tests/e2e.py
```

需要 Python 3.9+、tmux 和 zsh；`probe-loopback` 另用 `openssl` 在临时目录生成一次性 TLS 证书。默认使用已有模块缓存和 Go 1.26 以上版本离线构建当前工作区，不使用已安装的 `kubenav`。模块缓存尚未准备好时，先按仓库 README 准备依赖。

```sh
python3 tests/e2e.py --list
python3 tests/e2e.py --case native-picker --case zsh-sessions-protocol
python3 tests/e2e.py --binary /path/to/current/kubenav --baseline /path/to/v0.3.1/kubenav
```

`--case` 可重复。`--binary` 跳过当前工作区构建；`--baseline` 为历史兼容用例提供另行取得的旧二进制，运行器不会检出或构建历史版本。未传 `--baseline` 时，历史用例记录为 `skipped`。

[e2e-cases.jsonl](e2e-cases.jsonl) 是唯一的用例清单。每行给出稳定 ID、规格及章节、前提、按序操作和验证项；同名场景函数（连字符对应下划线）实现具体操作。交互通过独立 tmux PTY 发送按键并等待界面；检查机器协议时直接捕获原始 stdout/stderr，避免 PTY 转换。每条独立创建临时 HOME、XDG 配置、配置库和 tmux socket；场景只操作合成数据、回环 API 或专用假 SSH。执行后关闭 tmux 并清理临时目录。

每次运行在 [`results/`](../results/README.md) 生成独立批次。失败返回非零，正常中断保留已写入的结果；未执行的选中用例登记为 `not_run`。`--list` 和参数校验不会创建批次。

## 覆盖率复核

采集步骤见 [CI 的 `e2e` 作业](../.github/workflows/ci.yml)，口径见[测试规范](../docs/testing.md#覆盖率与回退)。在仓库根目录，将本次 CI 产物解压到 `cov/`，另存同平台、同工具链基准提交的 `summary.json` 后可重算：

```sh
git diff --no-renames -U0 "$base" HEAD -- cmd internal > cov/changes.diff
python3 tests/coverage.py cov --baseline /path/to/base/summary.json --diff cov/changes.diff
```

`base` 是本次比较的基准提交。两个参数可独立省略。脚本只读 `unit.out`、`e2e.out`、`zsh.out` 和可选比较输入，重建 `combined.out` 和 `summary.json`；不要混用不同运行的三份文件。

## 验收边界

- 本地套件覆盖 CLI/TUI/zsh 交互、合成旧文件迁移、模拟 SSH、回环探测、命名空间切换（在线列表与 exec 离线兜底）和同版本整库恢复。真实 SSH、目标集群、外部认证及真实迁移/回退需另行授权；macOS/Ubuntu 远端 CI 仍是发布门槛。
- `historical-cli-protocol` 用 `KUBENAV_HOME` 和旧版的 `KSWITCH_HOME` 指向同一个旧库，比较退出码和机器输出的原始字节，并验证当前命令仍能用 `KSWITCH_HOME` 读取旧库。历史事务恢复、旧 v1 归档及不同版本并发用库需使用相应历史样本单独验证。
- 备份端到端案例检查真实恢复结果；并发时点与中途故障使用既有 `internal/terminal: TestBackupWaitsForConcurrentRefresh`、`internal/library: TestStorageSnapshotAndWriterShareLock`、`TestStorageCommitFailureRollsBack`、`TestStorageCrashRecovery`。过期预览和探测取消由 `internal/commands/importconfig: TestImportPlanRejectsAStalePreviewWithoutWriting`、`internal/terminal: TestTUIProbeCancellationReachesRequest` 等项目测试提供确定性覆盖，这些检查不由此脚本启动。
- 导入向导路径补全、TUI 批量元数据、已知的路径解析及受管 YAML 修复差距按规格移交继续跟踪。
