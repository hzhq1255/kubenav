# 探测与排障

> 核对基准：2026-12-25 / 0.5.1 列表状态

## 列表显示「未知」，当前终端连的是哪个集群？

先离线核对当前配置和目标条目。以下假设条目叫 `dev`，有重名时用完整 ID。

```sh
kubenav current
kubenav show dev
```

对照 context 和 API 地址。若两者不同，先查[当前终端覆盖和隔离会话](switch-scope.md)。确认目标地址可信且有访问授权后，按要排查的范围选一条：

```sh
kubenav probe                    # 当前实际生效的配置，包括库外配置
kubenav probe dev --timeout 8s   # 指定受管条目，无需切换
```

探测会向目标发送请求，可能使用配置中的凭据。它不切换全局默认，也不修改 kubeconfig。库外结果只在本次显示；受管条目的历史由各终端共享。探测 `dev` 后再运行 `kubenav show dev` 核对上次探测时间和服务状态。身份诊断和接口尝试只在本次结果中可见。

## 服务可用，为什么命令仍会失败？

先看 `/version` 的服务状态，再看 `SelfSubjectReview` 的身份结果。两项并行检查。需要准确区分时，运行 `kubenav probe dev -o json`，按下面的顺序读结果：

1. **`service.status`**：`available` 表示版本接口返回了合法版本。若为 `networkUnavailable` 或 `timeout`，先检查地址、网络和代理；`tlsError` 时核对证书、主机名和 CA，勿跳过校验。`externalAuthenticationRequired` 表示配置依赖 `exec` 或 `auth-provider`，探测不会运行这些程序，也未向服务发请求。
2. **`authentication.status`**：`failed` 表示身份检查返回 `401` 或匿名身份。即使版本接口正常，也要核对用户引用和凭据来源，必要时[刷新条目](import-refresh.md)再探测。`permissionDenied` 或 `unsupported` 时查看 `authentication.attempts`，区分检查被拒和接口不可用。
3. **`success`**：服务可用且身份未明确失败时为 `true`。因此身份检查返回 `403` 仍可能成功；若是版本接口返回 `403`，服务检查就失败。即使身份为 `verified`，也需另行确认具体业务操作的权限。

若 `service.status` 为 `available`、身份为 `failed`，命令退出 `1`。对于已成功保存本次结果的受管条目，`kubenav ls --status available` 仍能筛到该条目。配置未变时，列表显示「认证失败」，记录满 24 小时后显示「上次：认证失败」。详见[查询与筛选](query-and-output.md)。

## 批量检查退出 1，哪些结果还能用？

仅在获准访问全部受管目标时使用 `--all`。以下命令保留退出码，单项失败也会显示已完成的结果：

```sh
rc=0
kubenav probe --all -o json || rc=$?
printf 'probe exit: %s\n' "$rc" >&2
```

按 `id` 与 `kubenav ls -o json` 对照，逐项检查 `success`。缺行或 stdout 为空时查看 stderr，配置读取失败的目标没有结果行。若已有结果但历史保存失败，也会退出 `1`；先用 `show` 核对条目是否在探测期间变化，确认后再单独探测。分享诊断前遮盖地址、路径和身份信息。完整字段和退出码见 [`probe` 契约](../modules/commands/probe/probe.md)。
