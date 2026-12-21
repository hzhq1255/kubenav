# D01：打开配置库的本机基准

2026-12-21，`913d174`，macOS arm64，Apple M4，`CGO_ENABLED=0`。结论：保留每次打开受管库时的版本、对象和 DDL 校验。没有实测依据支持引入缓存或放宽检查。仅为减少一次版本查询而调整版本一致性检查的收益有限，本轮保留原实现。

## 独立进程，单位 ms（中位数 / P95）

| 条目数 | `ls` | `current --prompt` 受管 | `current --prompt` 外部 |
| ---: | ---: | ---: | ---: |
| 1 | 14.94 / 16.53 | 16.53 / 21.60 | 15.82 / 17.39 |
| 10 | 20.21 / 23.65 | 22.30 / 24.37 | 20.11 / 26.41 |
| 100 | 32.58 / 34.46 | 22.58 / 30.53 | 20.44 / 22.75 |
| 1000 | 105.18 / 116.70 | 24.77 / 35.37 | 16.67 / 18.77 |

每档使用独立临时 HOME 和库。用 `Store.With` 和 `Apply` 一次写入合成的单 context YAML，名称及 context 为 `dev0000` 起的顺序编号，namespace 为 `demo`，无凭据。`use dev0000` 后用 `ls -o json` 检查条目数。外部场景用 `KUBECONFIG` 指向库外副本，context 改为 `outside`。无网络请求。

按表顺序逐组执行，Python `subprocess.check_output` 收集 stdout，非 TTY、`NO_COLOR=1`，用 `perf_counter` 计时。每组预热一次再取 21 次独立进程耗时，P95 取升序第 20 个样本。包含进程启动和输出，不含主题渲染。样本少且未随机交错，外部场景的波动不能解释为库规模的影响。

## 进程内，单位 µs/op

临时 Go 基准在 100 条库上用 `testing.B.Loop` 分项测量，单轮 `-benchtime=300ms`。除开关连接外，均复用已打开的事务会话。

| 操作 | 平均耗时 |
| --- | ---: |
| `openDB`（rw）及 Close | 208.65 |
| 单独读取 `user_version` | 11.67 |
| `validateSchema`（含内部版本读取） | 48.34 |
| `recover`（无待恢复事务） | 25.18 |
| `ReadCurrent` + `InspectManaged`，单条 | 91.72 |
| `ReadCurrent` + `Digest`，单条 | 33.37 |
| `Session.List`，100 条元数据 | 396.86 |

`ls` 在 `directory.Catalog` 中逐条执行 `managed.InspectCurrent`，不逐条校验 Schema。两项单条基准都含文件读取，不可相加；摘要对照也不代表 `ls` 计算了每条摘要。热连接耗时不能直接当成修改代码后的端到端收益。若后续优化大库列表，优先分析逐条读取和解析，保留外部修改的可见性。
