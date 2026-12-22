# 开发验证

在仓库根使用 Make、Git、Python 3.9+、Go 1.26+ 和 zsh。先执行 `go mod download`。历史检查还需要完整 Git 历史和 C 编译器；首次运行前执行 `bash tests/integration.sh prepare`，在临时目录缓存固定版本的 Go 依赖。检查阶段禁用 Go 模块下载，缺失依赖时先单独准备。

| 命令 | 范围及额外依赖 |
|---|---|
| `make check` | gofmt 只读检查、vet、zsh 语法、架构、文档、Skill 和 Python 单测 |
| `make test` / `make race` | 全量 Go 测试 / 开启 CGO 的竞态检测（需 C 编译器） |
| `make e2e` | 固定历史版本、当前版、tmux、openssl、真实 zsh，需 Bash 和 tar |
| `make coverage` | Go 测试及带插桩的完整 E2E、zsh；输出 `results/coverage/` |
| `make benchmark` | 独立进程与 Go 微基准；输出 `results/benchmark.json` |
| `make security` | 依赖校验和三个扫描器，需联网读取 Go 漏洞库、Git 历史和 tar |
| `make verify` | 依次执行 check、test、race、security、coverage（含 E2E）、benchmark |

`PASSED` 表示该项满足门禁，仍需检查告警。`FAILED` 返回非零，后续项记 `NOT_RUN`。定向 E2E 可有 `skipped`，完整检查遇到缺项立即失败。CI 在 Ubuntu amd64 核对四份交叉编译归档的目标平台，实际运行 Linux amd64 包。

### 安全检查

扫描器版本与安装命令见 [CI 的 Prepare pinned scanners](../.github/workflows/ci.yml)：`govulncheck` v1.11.0、`gosec` v2.30.0、`gitleaks` v8.30.1。本地按需将三条 `go install` 的 `GOBIN` 指向专用目录，再把该目录加入本次命令的 `PATH`。检查入口不安装工具。

`go mod verify` 校验模块缓存。Gitleaks 扫描当前 Git 文件和未忽略的新文件，退出 10 表示命中。gosec 检查高严重度且高置信度的问题。govulncheck 对照同一工具链、同一漏洞库下的 v0.4.1，按公告、包、接收者和函数识别新增可达符号。新增命中、依赖校验失败或工具异常均阻断；已有公告需复核调用场景和修复版本。仅在隔离目录查看原始诊断，避免将源码片段或凭据写入日志。

### 性能比较

每项预热一次，默认取 21 个独立进程样本，记录中位数和 P95。`ls`、受管和外部提示符遍历 1/10/100/1000 条库；另测切换、导入、备份与恢复。Go 微基准记录 `ns/op`、`B/op` 和 `allocs/op`。用 `BENCHMARK_SAMPLES` 调整样本数，`BENCHMARK_BASELINE` 指向另存的同机 JSON。平台、Go、样本数或测量口径不符时显示 `N/A`；中位数增加超过 20% 时告警。比较前核对 SHA、工作区及主机负载，微基准单独复核。

## tmux 端到端验收

从仓库根目录运行：

```sh
python3 tests/e2e.py
```

需要 Python 3.9+、tmux 和 zsh；`probe-loopback` 另用 `openssl` 在临时目录生成一次性 TLS 证书。默认使用已有模块缓存和 Go 1.26 以上版本离线构建当前工作区，不使用已安装的 `kubenav`。模块缓存尚未准备好时，先按仓库 README 准备依赖。

```sh
python3 tests/e2e.py --list
python3 tests/e2e.py --case native-picker --case zsh-sessions-protocol
make e2e
```

`--case` 可重复。`--binary` 跳过当前工作区构建；单独运行 Python 时，缺 `--baseline`（0.3.1）或 `--previous`（0.4.1）会跳过对应场景。`make e2e` 从固定提交构建两版，启用 `--strict`，要求全清单通过。`previous-v2-protocol` 对照 v2 库、结构化输出、隔离运行及备份恢复。构建前检查 0.4.0 到 0.4.1 的 `cmd/`、`internal/`、Go 依赖和插件无差异才复用结果。

[e2e-cases.jsonl](e2e-cases.jsonl) 是唯一的用例清单。每行给出稳定 ID、规格及章节、前提、按序操作和验证项；同名场景函数（连字符对应下划线）实现具体操作。交互通过独立 tmux PTY 发送按键并等待界面；检查机器协议时直接捕获原始 stdout/stderr，避免 PTY 转换。每条独立创建临时 HOME、XDG 配置、配置库和 tmux socket；场景只操作合成数据、回环 API 或专用假 SSH。执行后关闭 tmux 并清理临时目录。

每次运行在 [`results/`](../results/README.md) 生成独立批次。失败返回非零，正常中断保留已写入的结果；未执行的选中用例登记为 `not_run`。`--list` 和参数校验不会创建批次。

## 覆盖率复核

`COVERAGE_BASE=v0.4.1 make coverage` 比较基准到工作区的已跟踪变更。`COVERAGE_BASELINE` 指定另存的 `summary.json`，`COVERAGE_STRICT=1` 启用参考下限。采集步骤见 [CI 的 `e2e` 作业](../.github/workflows/ci.yml)，口径见[测试规范](../docs/testing.md#覆盖率与回退)。将本次 CI 产物（含 `toolchain.json`）解压到 `cov/` 后可重算：

```sh
git diff --no-renames -U0 "$base" HEAD -- cmd internal > cov/changes.diff
python3 tests/coverage.py cov --baseline /path/to/base/summary.json --diff cov/changes.diff
```

`base` 是本次比较的基准提交。两个参数可独立省略。脚本只读 `unit.out`、`e2e.out`、`zsh.out` 和可选比较输入，重建 `combined.out` 和 `summary.json`；不要混用不同运行的三份文件。

## 验收边界

- 本地套件覆盖 CLI/TUI/zsh 交互、合成旧文件迁移、模拟 SSH、回环探测、命名空间切换（在线列表与 exec 离线兜底）和同版本整库恢复。真实 SSH、目标集群、外部认证及真实迁移/回退需另行授权。发布前须通过四平台交叉构建、归档检查和 Linux amd64 运行测试；平台特有行为按风险补测，详见[发布门禁](../docs/release.md#测试门禁)。
- `historical-cli-protocol` 用 `KUBENAV_HOME` 和旧版的 `KSWITCH_HOME` 指向同一个旧库，比较退出码和机器输出的原始字节，并验证当前命令仍能用 `KSWITCH_HOME` 读取旧库。历史事务恢复、旧 v1 归档及不同版本并发用库需使用相应历史样本单独验证。
- 备份端到端案例检查真实恢复结果；并发时点与中途故障使用既有 `internal/terminal: TestBackupWaitsForConcurrentRefresh`、`internal/library: TestStorageSnapshotAndWriterShareLock`、`TestStorageCommitFailureRollsBack`、`TestStorageCrashRecovery`。过期预览和探测取消由 `internal/commands/importconfig: TestImportPlanRejectsAStalePreviewWithoutWriting`、`internal/terminal: TestTUIProbeCancellationReachesRequest` 等项目测试提供确定性覆盖，这些检查不由此脚本启动。
- 导入向导路径补全、TUI 批量元数据、已知的路径解析及受管 YAML 修复差距按规格移交继续跟踪。
