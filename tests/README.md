# 开发验证

在仓库根使用 Make、Git、Python 3.9+、Go 1.26.12+ 和 zsh。先执行 `go mod download`。历史检查还需要完整 Git 历史和 C 编译器；首次运行前执行 `bash tests/integration.sh prepare`，在临时目录缓存固定版本的 Go 依赖。检查阶段禁用 Go 模块下载，缺失依赖时先单独准备。

验证安全修复时，先用 `GOTOOLCHAIN=local go version` 核对 `PATH` 中的工具链。1.26 分支至少用 1.26.12，1.27 分支至少用 1.27.5。质量脚本设置 `GOTOOLCHAIN=local`，只在外层指定 `GOTOOLCHAIN` 不会切换检查所用的 Go。

| 命令 | 范围及额外依赖 |
|---|---|
| `make check` | gofmt 只读检查、vet、zsh 语法、架构、文档、Skill 和 Python 单测 |
| `make test` / `make race` | 全量 Go 测试 / 开启 CGO 的竞态检测（需 C 编译器） |
| `make e2e` | 固定历史版本、当前版、tmux、openssl、真实 zsh，需 Bash 和 tar |
| `make coverage` | Go 测试及带插桩的完整 E2E、zsh；输出 `results/coverage/` |
| `make benchmark` | 独立进程与 Go 微基准；输出 `results/benchmark.json` |
| `make tools` / `make tools-check` | 按需安装项目扫描器 / 只读检查版本 |
| `make security` | 本地按需、CI 必跑；依赖校验和三个扫描器，需联网读取 Go 漏洞库、Git 历史和 tar |
| `make verify` | 本地依次执行 check、test、race、coverage（含 E2E）、benchmark，不安装工具、不执行安全扫描 |
| `make report` | 只汇总上次 `make verify` 批次，不执行检查；缺证据、失败或跳过必需验收时非零退出 |

`PASSED` 表示该项满足门禁，仍需检查告警。`FAILED` 返回非零，后续项记 `NOT_RUN`。定向 E2E 可有 `skipped`，完整检查遇到缺项立即失败。CI 在 Ubuntu amd64 核对四份交叉编译归档的目标平台，实际运行 Linux amd64 包。

### SSH 交互专项验收

CLI 与全屏的控制连接测试使用[共享模拟 SSH](../testdata/sshfixture/control.go)。临时 `ssh` 软链指向正在运行的 Go 测试程序，避免首次执行新脚本的等待耗尽能力检查时限。测试保留独立进程、控制路径和读取顺序检查；仅在辅助进程中取消 Race 退出前的额外等待。该夹具位于根模块的 `testdata/`，与下方独立模块的回环服务分开。

回环服务的依赖单独锁定在 [tests/testdata/go.mod](testdata/go.mod) 和 `go.sum`，不加入产品模块。首次运行专项验收或本地安全扫描前，在仓库根目录执行：

```sh
(cd tests/testdata && GOWORK=off go mod download && GOWORK=off go mod verify)
```

有 OpenSSH 客户端和 tmux 时运行 `python3 -B tests/ssh_loopback.py`。`--fixture-only` 仅检查夹具，不验收产品。脚本离线构建回环服务，使用独立主机信任、合成身份及真实终端验证导入、刷新与取消清理。CI 在 gosec 扫描前单独下载、校验并检查夹具依赖能否加载。回环专项不纳入默认 E2E，也不替代授权环境的真实 sshd 验收。

### 需求追踪与质量报告

`make verify` 创建独立 `results/quality-<批次>/` 并汇总 `report.md`、`report.json`。失败后仍汇总，后续项为 `NOT_RUN`。单独执行检查时可显式指定同一个新批次，例如：

```sh
export QUALITY_BATCH="local-$(date -u +%Y%m%dT%H%M%SZ)"
make check test race coverage benchmark
make security  # 可选，已准备扫描器时运行
make report
unset QUALITY_BATCH
```

显式批次不改变 `last-verify`。每个检查只能写入一次；改动源码、切换提交或复验时换新批次。不合并不同批次、工作区内容或 CI 尝试。`ci-` 前缀保留给 GitHub Actions。独立 Ubuntu 作业汇总同次运行证据，生成 Job Summary 和报告 Artifact。复算时把 Artifact 解压到 `results/quality-ci-运行号-尝试号/`，保留 `jobs.json`，在对应提交运行 `QUALITY_BATCH=ci-运行号-尝试号 make report`。若只重跑失败作业导致缺项，须重跑完整工作流。报告通过不等于已通过人工评审或获准发布。

`tests/report.py` 的 `SPEC` 指向 [0.5.0 冻结清单](../.agents/specs/2026-12-22-ssh-import/plan.md#验收追踪)，共 10 项需求、13 条验收条件。[0.4.5 清单](../.agents/specs/2026-12-23-quality-closeout/issue.md)保留供历史回归核对。验收 ID 格式为 `需求ID-AC序号`，证据用空格分隔：`go:包路径.Test名称`、`py:模块.类.方法`、`e2e:清单ID`。只采集实际执行结果，不按测试文件存在与否判通过。未关联为 `UNCOVERED`，有引用但无结果为 `NOT_RUN`。报告分别展示验收关联数、通过数和语句覆盖率，缺同条件比较基线时显示 `N/A`。外部验证与人工评审单独记录在工作项，不能用自动化报告替代。

随包测试使用相对 `internal/` 的路径。跨模块测试在 `tests/integration`，沿用 `go:integration.Test名称`。单独运行 `go test -race -count=1 ./tests/integration`；全仓使用 `./...`，仅指定 `./internal/...` 会漏掉集成测试。

### 安全检查

本地 `make verify` 未扫描时报告标记 `security: NOT_RUN`，不阻断本机验证，也不代表安全通过。显式执行 `make security` 仍会在失败时返回非零，同批报告保留失败。CI 必须完成全部安全检查，缺少任何一项都阻断。

需要本地复现时，先运行 `make tools`，再运行 `make tools-check` 和 `make security`。版本统一定义在 [security.py](security.py)。安装仅对缺失或版本不符的工具执行 `go install 包@版本`，写入被 Git 忽略的 `.tools/bin`；版本检查读取 Go 构建信息，不安装、不联网。扫描时优先使用该目录，仍可使用已有 PATH 中的工具。无需修改 shell 或 Go 全局配置。

`go mod verify` 校验模块缓存。Gitleaks 扫描当前 Git 文件和未忽略的新文件，退出 10 表示命中。gosec 检查高严重度且高置信度的问题。govulncheck 对照同一工具链、同一漏洞库下的 v0.4.1，按公告、包、接收者和函数识别新增可达符号。新增命中、依赖校验失败或工具异常均阻断；已有公告需复核调用场景和修复版本。仅在隔离目录查看原始诊断，避免将源码片段或凭据写入日志。

### 性能比较

大目录选择器另跑 `go test ./internal/cli/selector -run '^$' -bench BenchmarkSelectorLayout -benchmem -count=3`。该微基准在 1000/5000 个中英文长名称和同名 context 上交替使用 108、109 格排版宽度，测量完整重排，不含读库、终端绘制和进程启动。它不计入 `make benchmark` 的独立进程样本。

每项预热一次，默认取 21 个独立进程样本，记录中位数和 P95。`ls`、受管和外部提示符遍历 1/10/100/1000 条库；另测切换、导入、备份与恢复。Go 微基准记录 `ns/op`、`B/op` 和 `allocs/op`。用 `BENCHMARK_SAMPLES` 调整样本数，`BENCHMARK_BASELINE` 指向另存的同机 JSON。平台、Go、样本数或测量口径不符时显示 `N/A`；中位数增加超过 20% 时告警。比较前核对 SHA、工作区及主机负载，微基准单独复核。

## tmux 端到端验收

从仓库根目录运行：

```sh
python3 tests/e2e.py
```

需要 Python 3.9+、tmux 和 zsh；`probe-loopback` 另用 `openssl` 在临时目录生成一次性 TLS 证书。默认使用已有模块缓存和 Go 1.26.12 或更新版本离线构建当前工作区，不使用已安装的 `kubenav`。模块缓存尚未准备好时，先按仓库 README 准备依赖。

```sh
python3 tests/e2e.py --list
python3 tests/e2e.py --case native-picker --case zsh-sessions-protocol
make e2e
```

`--case` 可重复。`--binary` 跳过当前工作区构建；单独运行 Python 时，缺 `--baseline`（0.3.1）或 `--previous`（0.4.1）会跳过对应场景。`make e2e` 从固定提交构建两版，启用 `--strict`，要求全清单通过。`previous-v2-protocol` 对照 v2 库、结构化输出、隔离运行及备份恢复。构建前检查 0.4.0 到 0.4.1 的 `cmd/`、`internal/`、Go 依赖和插件无差异才复用结果。

[e2e-cases.jsonl](e2e-cases.jsonl) 是自动化用例清单。每行给出稳定 ID、规格及章节、前提、按序操作和验证项；同名场景函数（连字符对应下划线）实现具体操作。交互通过独立 tmux PTY 发送按键并等待界面；检查机器协议时直接捕获原始 stdout/stderr，避免 PTY 转换。每条独立创建临时 HOME、XDG 配置、配置库和 tmux socket；场景只操作合成数据、回环 API 或专用假 SSH。执行后关闭 tmux 并清理临时目录。

### 人或代理执行的补充场景

[e2e-manual.jsonl](e2e-manual.jsonl) 单列依赖输入节奏或末屏可读性的场景。交给人或独立代理逐行执行，不由 `e2e.py` 计分，不抵扣自动化门禁。能稳定断言的行为仍应加入自动化。

从指定提交构建二进制，按上面的隔离要求启动真实 tmux，禁用个人启动文件和插件。每轮从相同合成数据开始，按 `steps` 操作，对照 `assertions` 核实界面和最终状态。记录提交、场景 ID、执行者、终端尺寸及语言、按键与间隔、尝试次数、退出码、结果和脱敏截图或文本位置。未执行、无法判断或缺证据不能算通过。结果留在工作项或 PR；只保留脱敏证据，不提交原始终端历史。

每次运行在 [`results/`](../results/README.md) 生成独立批次。失败返回非零，正常中断保留已写入的结果；未执行的选中用例登记为 `not_run`。`--list` 和参数校验不会创建批次。

## 覆盖率复核

`make coverage` 为独立 zsh 脚本及其 `alpha`、`beta` 两个并发会话分别设置采集目录，再用 `go tool covdata textfmt` 合并为 `zsh.out`。如果脚本日志出现 Go 覆盖率元数据或计数写入失败，采集返回非零。单独执行 `zsh -f tests/shell.zsh <二进制>` 时无需指定采集目录。

`COVERAGE_BASE=v0.4.1 make coverage` 比较基准到工作区的已跟踪变更。`COVERAGE_BASELINE` 指定另存的 `summary.json`，`COVERAGE_STRICT=1` 启用参考下限。采集步骤见 [CI 的 `e2e` 作业](../.github/workflows/ci.yml)，口径见[测试规范](../docs/testing.md#覆盖率与回退)。将本次 CI 产物（含 `toolchain.json`）解压到 `cov/` 后可重算：

```sh
git diff --no-renames -U0 "$base" HEAD -- cmd internal > cov/changes.diff
python3 tests/coverage.py cov --baseline /path/to/base/summary.json --diff cov/changes.diff
```

`base` 是本次比较的基准提交。两个参数可独立省略。脚本只读 `unit.out`、`e2e.out`、`zsh.out` 和可选比较输入，重建 `combined.out` 和 `summary.json`；不要混用不同运行的三份文件。

## 验收边界

- 本地套件覆盖 CLI/TUI/zsh 交互、合成旧文件迁移、模拟 SSH、回环探测、命名空间切换（在线列表与 exec 离线兜底）和同版本整库恢复。真实 SSH、目标集群、外部认证及真实迁移/回退需另行授权。严格流程及触发完整 CI 的补丁须通过四平台交叉构建、归档检查和 Linux amd64 运行测试，详见[发布策略](../docs/release.md#发布策略)。
- `historical-cli-protocol` 用 `KUBENAV_HOME` 和旧版的 `KSWITCH_HOME` 指向同一个旧库，比较退出码和机器输出的原始字节，并验证当前命令仍能用 `KSWITCH_HOME` 读取旧库。历史事务恢复、旧 v1 归档及不同版本并发用库需使用相应历史样本单独验证。
- 备份端到端案例检查真实恢复结果；并发时点与中途故障使用既有 `tests/integration: TestBackupWaitsForConcurrentRefresh`、`internal/storage: TestStorageSnapshotAndWriterShareLock`、`TestStorageCommitFailureRollsBack`、`TestStorageCrashRecovery`。过期预览和探测取消由 `internal/importing: TestImportPlanRejectsAStalePreviewWithoutWriting`、`internal/tui: TestTUIProbeCancellationReachesRequest` 等项目测试提供确定性覆盖，这些检查不由此脚本启动。
- 导入向导路径补全、TUI 批量元数据、已知的路径解析及受管 YAML 修复差距按规格移交继续跟踪。
