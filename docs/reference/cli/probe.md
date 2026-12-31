# `kubenav probe`

> 核对基准：2026-12-31 / 0.7.0 批量探测进度与结果布局

在 `shell` 或 `run` 中不指定目标时，探测实际副本，不把结果写到可能已刷新的来源条目。指定受管目标时仍按其当前凭据探测和保存历史。

`internal/commands/probe` 在人读模式下通过终端选择指定目标，使用 [CLI 共用排版](../modules/cli-view.md) 展示服务状态、版本、身份检查及诊断。同名条目附带 ID。批量探测先输出所有已收集的行，再判断是否返回失败。

机器模式按名称或 ID 精确匹配，将已取得的结果交给 [protocol](../modules/protocol.md) 投影，逐项诊断交给终端。目标读取失败时不生成机器结果；历史保存失败时保留实时结论。

### 等待批量探测

显式 `--all` 的人读输出在 stdout、stderr 均为可着色终端，且进程占有 stderr 终端前台时显示进度。每个目标开始前更新 stderr 一行，显示已处理数、总数、当前名称和 `Ctrl-C` 提示。窄屏优先保留计数。已处理数包含读取、请求或保存失败的条目。正常结束时清除进度，再向 stdout 写一次结果。进度写入失败或短写后停止刷新，不重试探测。

单目标命令、JSON/YAML、任一输出流重定向、`TERM=dumb` 或设置了 `NO_COLOR`（含空值）时不显示进度。程序不读取按键。`Ctrl-C` 由系统发送 SIGINT，通常在 shell 中得到 130；中断时不补发汇总，最后可见计数不能证明已保存历史的数量。已提交的历史保留。

检查 API Server 是否可用。判定依据是 `/version` 能否返回合法版本；身份检查作为单独字段展示，不改变服务可用性结论，但身份认证失败（`401` 或匿名身份）仍使命令失败。

## 语法

```sh
kubenav probe [NAME|ID] [--timeout DURATION] [-o json|yaml]
kubenav probe --all [--timeout DURATION] [-o json|yaml]
kubenav probe --schema
```

## 选项

| 选项 | 默认 | 说明 |
| --- | --- | --- |
| [`--schema`](help.md#离线-schema) | `false` | 单独使用，离线描述三种范围共用的结果数组。不发请求、不写历史，不接受目标、`--all`、超时或输出选项 |
| `-o`、`--output` | 人读 | `json` 或 `yaml`，不接受显式 `table` |
| `--all` | `false` | 探测全部受管条目，不能同时给名称 |
| `--timeout` | `5s` | 单次探测超时，必须大于 `0` 且不超过 `1m` |

选项可在目标前后：`kubenav probe --timeout 8s dev` 与 `kubenav probe dev --timeout 8s` 等价。

## 行为

- **无参数**：探测当前实际生效的配置，可能是库外路径或多文件合并结果；库外配置不写入探测历史。
- **指定名称或 ID**：按受管规则读取并校验该条目，先核对文件与摘要，再核对单 context 和引用；选择取消时不探测。
- **`--all`**：遍历全部受管条目；库为空时报「没有可探测的条目」。
- 探测过程不运行 kubeconfig 的 `exec` 或 `auth-provider`，不额外放宽 TLS 校验，也不跟随重定向。
- 保存结果前在库锁内核对条目 ID、目录摘要和磁盘实际摘要；探测期间配置发生变化时不保存本次结果并报错，避免把旧凭据的结果写到刷新后的条目。

### 服务状态

`/version` 返回合法版本即 `available`，这是唯一决定服务状态的值；状态会写入条目的「上次探测」历史。其他结果按失败原因分类，显示为明确短词，不只靠颜色表达。

### 身份检查

版本与身份请求并行。身份请求结果为网络不可达时，交互终端和全屏详情显示「身份未确认：网络不可达」。不据此推断认证失败，也不改变服务判定、退出码或机器字段。

通过 `SelfSubjectReview` 查询 API Server 识别到的身份，参考 `kubectl auth whoami`：

- 按 `v1` → `v1beta1` → `v1alpha1` 顺序尝试；
- 只有在端点返回 `404`、`405` 或 `410` 时，才在同一个探测超时内尝试下一版；
- 三版端点均返回上述状态码时，命令行与全屏结果显示「身份未确认：尝试的检查接口均不受支持」（`identity unconfirmed: none of the review endpoints are supported`）。该提示不改变服务可用的结论，也不能据此推断集群版本。机器字段 `authentication.status` 仍为 `unsupported`；
- 身份检查返回 `401` 或 `system:anonymous` 时整体判定为认证失败；
- 权限不足、响应异常等其他身份结果只作提示，不改变服务状态或整体结论。若 `/version` 返回合法版本而身份检查返回 `401` 或匿名身份，受管条目成功保存本次结果后，历史记录为服务可用、整体失败。

### 状态取值

| 英文值 | 中文界面 | 含义 |
| --- | --- | --- |
| `not probed` | 未探测 | 没有历史结果 |
| `available` | 可用 | 服务可用 |
| `authentication failed` | 认证失败 | 服务字段表示 `/version` 返回 `401`；身份字段表示身份检查返回 `401` 或匿名身份 |
| `permission denied` | 权限不足 | 对应接口返回 `403`；`/version` 受限时服务探测失败，仅身份检查受限时无法确认身份 |
| `TLS error` | TLS 错误 | TLS 握手或证书校验失败 |
| `network unavailable` | 网络不可达 | 连接失败 |
| `timeout` | 超时 | 超出探测超时 |
| `invalid config` | 配置无效 | 受管 YAML 或 kubeconfig 无法解析 |
| `external authentication required` | 需要外部认证 | 配置依赖 `exec`/`auth-provider`，探测不执行 |
| `invalid service response` | 服务响应无效 | `/version` 返回无法解析的内容 |
| `unexpected service HTTP status` | 服务返回意外 HTTP 状态 | `/version` 返回非成功状态码 |

身份字段另有 `identity unverified`、`invalid identity review response`、`identity review server error` 和 `unexpected identity review HTTP status` 等提示值。原有筛选输入 `identity review API unavailable` 和「身份检查接口不可用」仍可识别。

## 输出（人读）

输出到 stdout。有尺寸的非 `dumb` 终端使用 Aurora 标题和分隔线。多个目标的名称、服务状态、版本、身份检查及接口尝试都能完整放下时按列展示，问题紧跟对应行。单目标、空间不足或管道输出按段显示：

```text
探测结果
  <名称>  服务状态：<状态>  Kubernetes 版本：<版本>
    身份检查：<身份结果>
    检查接口尝试：v1:404 → v1beta1:404 → v1alpha1:404
    问题：<错误原因>
```

- 标题「探测结果」下每个目标一段；名称后紧跟服务状态，宽屏可把 Kubernetes 版本放在同一行。
- 名称重复时在名称后附 `(<ID>)`，便于分辨目标；单个目标不重复附加。
- 剩余字段缩进为续行：服务状态（放不进首行时）、`Kubernetes 版本`、`身份检查`、`检查接口尝试`，失败时再加 `问题`。尝试链保留每个 API 版本和 HTTP 状态；没有状态码时用 `—`。
- `≥112` 列时名称、服务状态、版本可在同一行，字段标签和值对齐；`72–111` 列时版本改为续行，标签与值同排；`<72` 列名称与服务状态也放不下时，名称单独成行，其余字段继续缩进换行。
- 服务状态和身份结果使用语义色：可用/已认证为绿色，认证失败为红色，其他身份提示为黄色；`NO_COLOR`、非 TTY 和 `TERM=dumb` 下不使用 ANSI，`dumb` 下箭头和占位改为 ASCII。
- 输出流不是 TTY 时按 80 列折行参考；完整尝试链和错误原因保留，不静默截断。
- 人读结果不是稳定解析格式；`--all` 的部分失败仍会输出所有已探测行，不能用整体退出码判断某一行是否可用。

## 退出码

人读结果写入失败时停止输出，仍按探测和历史保存结果判定状态。JSON/YAML 写入失败或短写时退出 `1`，优先报告输出错误，不追加逐目标诊断，也不撤销已保存的历史。脚本须先确认结果完整，再处理部分目标失败的批次。

| 情况 | 退出码 |
| --- | --- |
| 所有目标都未产生失败判定（服务可用且未明确认证失败，历史保存无错误） | `0` |
| 单个目标失败（含身份 `401` 或匿名身份） | `1`，错误给出该次具体原因 |
| 多个目标中任意一个失败 | `1`，人读错误为「至少有一个条目探测失败。」；已完成的行仍输出 |
| 选择条目时取消 | `2` |
| 探测过程取消 | CLI 保留系统信号处理，见[等待批量探测](#等待批量探测)；全屏 TUI 的取消在 [`tui`](tui.md) 中处理 |

## 副作用与错误边界

- 受管条目、指定条目和 `--all` 的结果写入条目的「上次探测」历史（UTC 时间、服务状态、Kubernetes 版本和整体结论）；不保存身份诊断和尝试链。
- 当前生效配置在库外时只输出结果，不修改目录。加载期间受管入口改指其他条目或接管外改失败时，停止探测并报错，不当作库外成功。
- 探测只读 kubeconfig 并访问 API Server；不运行外部认证程序，不写 kubeconfig 或全局软链。
- 读取当前配置时先持全局锁取得快照；读取条目、保存结果和 `--all` 遍历使用库锁与库事务。
- 指定受管目标时，合法外改先接管再探测；相对凭据路径从受管 YAML 所在目录解析，不从命令的工作目录读取。探测当前配置则按实际加载入口解析。若加载后同一 context 的凭据被替换，已取得的结果仍可查看，但不会写到新凭据的历史中。
- 历史结果只说明上次探测时的情况，不能证明当前文件可用。人读 `ls` 参考最近 24 小时的整体结论，`--status` 仍按配置问题和历史服务状态筛选。
- 首次运行会按全局启动流程创建设置文件和库锁；与探测结果无关。

## 机器协议

`-o json` 和 `-o yaml` 有结果时始终输出数组，单目标也一样。指定目标只接受完整 ID 或区分大小写的唯一精确名称，不弹菜单。每行字段：

| 字段 | 含义 |
| --- | --- |
| `id`、`name` | 受管 ID 与名称；库外配置和独立副本为 `null` 与实际 context 名称 |
| `service.status`、`service.version` | 版本端点结论；未取得合法版本时版本为 `""` |
| `authentication.status` | 身份检查结论，未发起时为 `notChecked` |
| `authentication.attempts` | 按请求顺序列出 `apiVersion`（如 `v1`）和 `httpStatus`（整数，未收到响应为 `null`）；未发起时为 `[]` |
| `success` | 服务可用且身份未明确失败。`403` 或不支持身份接口不能证明已认证，也不代表有业务权限 |

共同失败值：`permissionDenied`、`tlsError`、`networkUnavailable`、`timeout`、`invalidConfig`。服务另有 `available`、`authenticationFailed`、`externalAuthenticationRequired`、`invalidServiceResponse`、`unexpectedServiceStatus`。身份另有 `notChecked`、`verified`、`failed`、`unverified`、`unsupported`、`invalidReviewResponse`、`reviewServerError`、`unexpectedReviewStatus`。

未读到配置时不生成该行；没有已完成结果时 stdout 为空。读取或保存失败的诊断写入 stderr，受管批次按 ID 标识，退出 `1`。保存失败仍输出已取得的结果，`success` 不因保存错误改变。历史筛选仍用 [`ls --status`](ls.md)，不把实时枚举当作历史状态值。

## 相关文档

- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [`ls`](ls.md)（历史状态筛选）
- [`show`](show.md)（条目详情与上次探测）
- [`tui`](tui.md)（可取消的单项/批量探测）
