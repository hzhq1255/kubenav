# 0.4.2 质量工程：评审与验证记录

2026-12-21，`v0.4.1`（`0fb1233`）至本地未提交工作区，macOS arm64 / Apple M4 / Go 1.27.4。架构评审通过，P0、P1、P2、P3 均为 0。候选提交及四平台远端 CI 尚未验证。

## 边界与完整性

- 按[包职责与依赖](../../../docs/architecture.md#包职责与依赖)核对：`cmd/`、Go 生产代码、模块依赖和插件无变更。`library` 的基准仅在测试中打开合成库；并发测试经现有 `SwitchDefault` 入口。未增加业务用例、直接生产写入或 CLI/TUI 分支。
- 按[兼容契约](../../../docs/architecture.md#兼容契约)和[变更完整性](../../../docs/coding-rules.md#变更完整性)核对：机器协议、会话、锁顺序、Schema 与归档格式保持原样。开发入口、CI、README、测试规范、发布门禁及技能说明同步。本次无需为已有用户重新发布二进制；正式版本决策留到验收。
- 首轮 Go、Race 和覆盖率测试在 `TERM=dumb` 下触发 `TestCatalogListAtTerminalWidths` 和 `TestProbePersistsManagedResultsAndListStaysOffline` 的 Unicode 断言失败。两项测试局部指定 xterm，保留原断言和独立 dumb 测试。外层 `TERM=dumb` 定向复验通过。

## 本地证据

补齐离线依赖约束和采集环境校验后再次执行严格模式 `make verify`，全部通过。最终批次 `results/batch-20261221T094129Z-cfjskxbq`，13 项通过、0 失败、0 跳过、0 未执行，覆盖率与首轮相同。1000 条 `ls` 中位数/P95 为 45.91/46.22 ms，受管提示符 9.54/9.95 ms；首轮性能告警未复现。

- **QE01、QE02**：[入口](../../../tests/README.md)和 `tests/test_quality.py`。`make check` 通过：13 包、42 页文档、6 个 Skill、两组各 7 个 Python 测试。合法依赖放行，跨命令、反向依赖、直接 SQL 和第三方目录依赖被拒。指定不存在的 Go 后 `PASSED format`、`FAILED vet`、`NOT_RUN zsh`，Make 返回 2。无历史参数的定向批次 `batch-20261221T094114Z-9jm3xr37` 记录跳过，严格模式缺历史返回 1。
- **QE03**：`go mod verify`、gosec 高危高置信检查、Gitleaks 通过。合成正常和风险文件的 Gitleaks 返回 0/10，移除扫描器路径后 `make security` 返回 2。`actionlint` v1.7.12 通过；artifact v7、cache v5 使用 Node 24，只有创建 Release 的作业获写权限。远端弃用提醒需在下一次运行确认。
- **QE04**：21 次采样、20 组独立进程、7 项 Go 微基准。首次完整验证 1000 条 `ls` 中位数/P95 为 50.29/72.17 ms，受管提示符 10.02/11.04 ms，Schema 17.92 μs、4584 B、90 次分配。相对同机同工作区先前样本，库外提示符 `external/100` 增加 26.9%，触发告警。两次运行生产实现相同，不能据此认定版本退化。20% 为本轮告警参数；异构条件和无基线返回 N/A。
- **QE05**：严格模式 `COVERAGE_STRICT=1 COVERAGE_BASE=v0.4.1 make verify` 通过。批次 `results/batch-20261221T094012Z-bmzd6hsv`，Go 88.3%、E2E 75.8%、综合 90.3%、存储 86.0%。无生产变更块、无同条件历史基线，两项 N/A；不跨平台比较 Linux 历史值。合成变更块 0% 时默认退出 0、严格退出 1；单测覆盖回退 0.5 与 0.6 个百分点。
- **QE07**：完整 E2E 13/13，含真实 tmux 和隔离 zsh，另跑 `tests/shell.zsh`。`historical-cli-protocol` 用 `459ce6a` 验证 v1 升级、失败取消、旧版恢复及保留协议；0.4 已删除的顶层名称、`help` 和 `-e` 按兼容契约处理。`previous-v2-protocol` 用 `0fb1233` 对照退出码、两条输出流、JSON、`run` 和归档恢复后的 ID 与内容。`tests/integration.sh` 确认 `88bd4cd..0fb1233` 的 cmd、internal、go.mod、go.sum 和插件零差异，复用 v2 证据。
- **QE10**：5 套版本化数据集及 `skill-eval` 校验器；旧数字编号保存在 `legacy_id`，未改历史归档。缺引用、非法 ID 均触发失败。临时复制用户 Skill 正文及 references 共 7 个文件，逐项比较一致，未修改个人安装。D04 继续暂缓。

### QE06 故障与恢复

| 风险 | 证据与观察点 |
|---|---|
| 事务中断、提交失败 | `TestStorageCrashRecovery`、`TestStorageCommitFailureRollsBack`：恢复目录与受管文件 |
| 空间不足 | 新增 `TestStorageFullAndRetry`：限制测试连接页数，验证 SQLITE_FULL、两次重开、事务清理及原操作重试 |
| 权限、数据库与 YAML 损坏 | `TestStorageRejectsAliasedRootsAndLocks`、`TestRestoreAndLookupRejectUnsafeLayout`、`historical-cli-protocol`：拒绝不安全布局，损坏 YAML 不触发迁移备份 |
| 并发切换 | 新增 `TestConcurrentDefaultSwitch`：全局链接指向合法目标，两份原文件摘要不变 |
| 损坏备份 | `backup-restore`：截断归档，检查恢复拒绝和原库状态 |
| 会话异常退出 | `session-failures`、`TestCopyCleanupOwnershipAndRetry`、`TestCopyRegistrationAndAbandonedOwner`：副本归属和清理重试 |
| 迁移失败 | `TestMigrationRechecksFilesAndRetries`、`TestFailedMigrationLeavesV1Readable`：v1 可读、复核后重试 |

### 安全告警

govulncheck v1.11.0 同库同工具链复扫 `0fb1233`，以下 12 条公告均存在相同可达符号，无新增命中。涉及 HTTP/2、域名及 Unicode 处理和 JSON 解码，影响面包括网络交互和外部数据解析。可达性不足以判定实际可利用性。发布前及工具链、依赖或调用路径变化时复查公告、调用条件和修复版本；本轮未升级产品依赖。

`GO-2026-4918`、`5026`、`5970`、`6603`、`6610`、`6611`、`6612`、`6617`、`7038`、`7049`、`7051`、`7052`（均为 GO-2026）。

## 2026-12-21 验收复核

**本地通过，远端待验。** 远端 `main` 仍为 `0fb1233`。无候选提交，不能沿用 0.4.1 的绿色 CI。未推送或发布。以下批次和采集文件在本机 `results/` 下保留，不纳入 Git。

### 隔离复验与故障注入

- 初始独立副本覆盖 332 个文件（含未跟踪文件），按路径和内容计算的摘要与工作区一致。`make verify` 通过，批次 `batch-20261221T094810Z-v29sofu7`。另用 Go 1.26.10 运行 `make check test` 通过。`TestConcurrentDefaultSwitch`、`TestStorageFullAndRetry`、`TestMigrationRechecksFilesAndRetries`、`TestCopyCleanupOwnershipAndRetry`、`TestStorageCommitFailureRollsBack` 在 Race 下各跑 20 次通过。
- 在副本中实际注入 SQL 直连、命令互引、catalog 第三方依赖，检查器逐例返回 1。删除被引用文件和改回数字 ID 均返回 1，恢复后通过。Gitleaks 合成命中返回 10，gosec 报 G402；缺扫描器时 Make 返回 2。缺 Go 和格式异常均阻断后续检查，未改写输入。
- 新发现并修复：`tests/integration.sh:8` 中 Bash 将中文逗号的一部分解析为变量名，缺历史提交时误报 `unbound variable`。明确变量边界后，空仓库返回缺失提交 SHA 和补齐提示，Make 返回 2。`tests/test_quality.py:23` 增加回归。Python 单测共 15 项通过；重复传同一路径使严格模式退出 1，13 项全部未执行。修复后普通 E2E 批次 `batch-20261221T094911Z-eufqd7yv` 通过。复审仅涉及测试脚本和回归用例，P0/P1 仍为 0。
- `actionlint` 通过。用 `tests/package.sh` 交叉构建 Linux、macOS 的 amd64 和 arm64 四份归档，逐份检查单一可执行文件、架构、系统和 `CGO_ENABLED=0`。macOS arm64 解包后通过 `tests/shell.zsh`。其余三个目标未原生执行，四平台 CI 仍为必要条件。

### 同条件比较

基线保留 0.4.1 的生产实现与 Go 测试，使用本轮 13 项场景和采集脚本。旧版在 `TERM=dumb` 复现上文两项失败，统一改用 `TERM=xterm-256color` 后通过（`batch-20261221T094833Z-9ul03ept`）。候选首次对照 `batch-20261221T094833Z-efsbg4sr` 运行期间脚本被编辑，Bash 输出 `unexpected EOF`，虽然入口显示通过，但缺少覆盖率产物，整轮作废。避免在采集期间改动脚本，核对产物时间和实际内容。

最终以 Go 1.27.4、darwin/arm64、CGO 关闭、相同终端和 `COVERAGE_STRICT=1` 运行 `make verify`。执行前后校验脚本摘要一致。批次 `batch-20261221T095221Z-su0f1jox` 13/13，0 失败、0 跳过、0 未执行，三份二进制 SHA-256 各异。逐项核对产物，归档 `coverage/acceptance-095221/{base,current}/` 和 `verify.txt`。

| 指标 | 0.4.1 | 工作区 | 变化（百分点） |
|---|---:|---:|---:|
| Go | 88.20% | 88.25% | +0.052 |
| E2E | 75.78% | 75.78% | 0 |
| 综合 | 90.18% | 90.23% | +0.052 |
| 存储 | 85.70% | 85.99% | +0.288 |

无可执行生产变更，变更块 N/A。额外验证版本不符时 N/A、下降 0.50 个百分点无告警、下降 0.60 个百分点告警、空执行或语句块不一致返回 1。

性能对照复用相同基准和测试辅助函数，基线生产文件与 v0.4.1 无差异。并行负载期间首轮相对开发样本出现 `backup/1`、`restore/1`、`use/10`、`ns/10` 告警。单独顺序采集两版各 21 个样本后，20 项中位数最大增幅为 `external/1` +14.04%，均未超过 20%。1000 条 `ls` 中位数/P95 为 44.86/45.68 ms，受管提示符 8.51/9.02 ms。未据单轮波动认定性能变化。

安全复核使用 2026-12-16T21:59:06Z 漏洞库，仍为上述 12 条。按本次扫描返回的修复版本，复查 `x/net` v0.64.0、`x/text` v0.39.0 和 Go 1.27.5 对应的修复范围；其他工具链分支需分别核实。未验证升级效果，未修改依赖。
