# `internal/kube`

> 核对基准：2026-12-25 / 工作区共享连接安全检查

[源码](../../../internal/kube) · [模块索引](../README.md)

kubeconfig 解析、单 context 拆分、合并读取、引用校验，以及 Kubernetes API 的版本、身份和命名空间探测。`ServerOrigin` 为修复预览和全屏目录提取协议、主机与端口，不改写配置和机器输出。Kubernetes 格式和探测协议集中在这里，不感知配置库。

## 职责

| 负责 | 不负责 |
| --- | --- |
| 解析 kubeconfig、读取文件和 16 MiB 上限 | 打开配置库、读写受管 YAML 或摘要 |
| 校验 context、cluster、user 引用和 HTTP(S) API 地址 | 选择条目、确认操作或本地化界面 |
| 生成可移植的单 context 配置并内嵌引用的凭据 | 执行 `exec` 认证程序或认证插件 |
| 合并 `KUBECONFIG` 路径并报告实际生效来源 | 判断条目是否属于库内（由 `activation` 认领） |
| 探测 `/version`、`SelfSubjectReview` 和命名空间列表 | 保存探测历史、决定退出码或渲染结果 |

## 边界与不变量

- **不执行配置中的程序。** 解析、拆分和探测都不会运行 `exec` 或 `auth-provider`；依赖外部认证时返回固定分类。
- **正文不进错误。** 解析失败、读取失败和探测失败只返回分类或固定文案，忽略下游响应正文，不泄露 token、私钥或 kubeconfig 内容。
- **单 context 是受管格式。** `InspectManaged`/`ParseManaged` 要求恰好一个 context、一个 cluster，以及至多一个对应 user；可选校验 context 名与目录记录一致。
- **相对引用依赖入口目录。** `ParseManaged` 按 client-go 的文件引用清单检查 CA、客户端证书、私钥、令牌文件和带路径的认证命令，区分无相对引用、目录内引用和越出目录的引用。不打开引用文件或运行认证程序，分类不写入机器输出。
- **摘要不在这里解释。** 本包只读取内容并校验结构；摘要比较和接管由 `managed` 与 `library` 完成。
- **探测以服务可用性为准。** 只有 `/version` 返回 HTTP `200` 且 `gitVersion` 合法才记为 `available`。身份检查是附注，不改变 `Status`；身份 `401`/匿名身份单独分类，由调用方决定命令结果。
- **超时只限制网络。** 探测和命名空间列表使用调用方提供的超时；取消直接返回，不用回退候选项掩盖。
- **外部认证前置失败不发请求。** `exec`、`auth-provider` 视为本地凭据条件不满足，返回 `external authentication required`。
- **命名空间列表有界。** 每页 100 条、最多 500 个名称、20 页、单页 1 MiB，默认超时 5 秒；只接受通过 DNS-1123 校验的名称。
- **不跟随重定向。** 探测和列表都把 HTTP 重定向当作最终响应处理。

## 接口

### 配置与引用

| 接口 | 用途 |
| --- | --- |
| `Parse(data) (*api.Config, error)` | 解析 kubeconfig；至少一个 context |
| `ReadFile`、`ReadLimited`、`MaxConfigBytes` | 读取常规文件并限制 16 MiB |
| `Contexts`、`Describe` | 排序列出 context；校验引用并返回 `Details`（context、cluster、user、namespace、server、依赖、隐式 namespace） |
| `Single` | 从来源配置生成单 context 配置；内嵌 CA、证书、私钥和 token 文件，按来源解析相对路径 |
| `Managed`、`InspectManaged`、`ParseManaged` | 校验受管单 context 配置及 context 对应关系 |
| `ParseManagedAt` | 用受管文件的入口目录解析相对引用，不重新读取 YAML |
| `Active.MatchesManaged` | 按加载时各自的来源路径核对生效 context、集群和用户，忽略多文件合并中未使用的对象 |
| `Details` | 结构化详情；`NamespaceImplicit` 区分显式 `default` 与省略值 |

`Single` 拒绝同时设置 CA 与 insecure TLS、只有证书或只有私钥、无法读取的引用，以及超过 16 MiB 的序列化结果。远端来源的相对 `exec` 命令没有本地对应目录，由导入来源拒绝。

### 生效配置

| 接口 | 用途 |
| --- | --- |
| `EffectiveLoader`、`NewEffectiveLoader` | 按 `KUBECONFIG` 路径次序合并；未设置时使用全局默认路径 |
| `Active` | 合并后的配置、`Details`、参与合并的 `Sources` 和各引用来源 `Origins` |

`Current` 失败时不区分缺失、不可读和无效（正文省略），调用方只能按整体错误处理。

`CurrentBound` 允许调用方在加载前固定受管入口的读取目标。文件按传入顺序合并，引用路径仍按原入口目录解析，不能用软链目标目录替代。

### 探测与命名空间

两条路径共用 [`apiClient`](../../../internal/kube/client.go)：创建客户端前拒绝外部认证，移除 URL 查询和片段，保留 API 路径，禁止跟随重定向。连接准备失败只返回分类。探测与命名空间列表分别管理请求总时限、取消、结果解析及空闲连接关闭。

| 接口 | 用途 |
| --- | --- |
| `Prober`、`NewProber` | `Probe(ctx, config, timeout) Result` |
| `Result`、`ReviewAttempt` | 服务状态、版本、身份分类和身份检查的版本/HTTP 尝试链 |
| `Status` 常量 | `Available`、`Authentication`、`Forbidden`、`TLSError`、`Network`、`Timeout`、`Invalid`、`ExternalAuth`、`InvalidServiceResponse`、`UnexpectedServiceStatus` 等 |
| `ValidateNamespace` | DNS-1123 label 校验，长度上限 63 |
| `ListNamespaces` | 带分页和上限的命名空间列表；失败返回 `ListError{Status}` 固定分类 |

身份检查按 `v1`、`v1beta1`、`v1alpha1` 顺序尝试，只在端点返回 `404`、`405` 或 `410` 时回退；`system:anonymous` 归为认证失败。身份响应上限 256 KiB，版本响应上限 64 KiB。

## 常见改动

| 改动 | 约束 |
| --- | --- |
| 新增探测状态 | 同步 `internal/terminal` 的中英文映射和契约页；不要把身份分类写进持久化状态 |
| 调整引用内嵌规则 | 明确相对路径按来源机器解析、绝对路径和 `exec` 的处理；补合成样例，不运行认证程序 |
| 放宽受管格式 | 说明旧条目和旧备份的读取方向；不能用同版本自测代替旧样例 |
| 新增 API 请求 | 沿用超时、正文上限、不跟随重定向和不执行认证程序的边界 |
| 新增命名空间来源 | 保持名称校验和有界分页，并说明离线回退由 `activation` 负责 |

## 验证

- `go test ./internal/kube -count=1`
- 涉及并发探测或取消时补 `go test -race ./internal/kube`
- 用回环 HTTP/TLS 服务和合成 kubeconfig 覆盖：版本成功/失败、身份 401/403/404 回退、匿名身份、外部认证、超时、重定向、超限响应和非法命名空间
- 不接真实集群或用户配置

## 相关文档

- [架构设计：切换与状态](../../architecture.md#切换与状态)
- [架构设计：配置库与外部文件](../../architecture.md#配置库与外部文件)
- [`internal/managed`](../managed/README.md)
- [`internal/commands/probe`](../commands/probe/README.md)
- [`internal/commands/activation`](../commands/activation/README.md)
