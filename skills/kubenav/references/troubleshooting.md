# 切换与探测排障

先在出问题的终端执行 `kubenav path` 和 `kubenav current -o json`，检查 `scope`、`configPaths` 和 `effective`。不要在其他终端修改全局默认来抵消局部覆盖。若只有提示符显示错误，核对 [Oh My Posh 的刷新钩子](oh-my-posh.md)。

## Probe 语义

0.7.0 起，在前台交互终端执行 `probe --all`，当 stdout 和 stderr 均支持颜色时，stderr 会显示已处理数和正在探测的目标。失败项也计入进度。`Ctrl-C` 中断后，之前已保存的历史仍在；用 `ls -o json` 按 ID 核对 `probe.time`。不要解析进度行或按计数推断成功。自动化继续使用 `probe --all -o json`。

`probe` 回答的是**“API Server 是否可用”**，不是“我是什么身份”。

- 状态列由 `GET /version` 决定：`available`（中文界面显示「可用」）、`authentication failed`、`permission denied`、`TLS error`、`network unavailable`、`timeout`、`invalid config`、`invalid service response`、`unexpected service HTTP status`、`external authentication required`。
- `SelfSubjectReview` 按 `v1 → v1beta1 → v1alpha1` 尝试，只在 `404/405/410` 时回退。接口缺失不代表身份已验证，也不单独导致探测失败。
- 服务不可用、身份检查返回 `401` 或识别为 `system:anonymous` 时，整体探测失败。
- `ls` 和 `current` 不访问 API Server。`ls` 的 Kubernetes 版本取自上次探测，显示版本和 API 地址不代表当前可用。0.5 起，列表参考最近 24 小时的整体结论。0.5.1 起，配置损坏显示「配置无效」；配置摘要变化、结论缺失、过期或时间在未来时，有历史显示「上次：…」，无历史显示「未知」。`--status available` 仍可能匹配认证失败或过期的条目。用 `kubenav probe ID` 重新检查，不要解析人读列表。

## 排障

- 切换后看起来没生效：检查 `kubenav current` 和 `echo $KUBECONFIG`。导出的会话配置会覆盖全局默认。
- `default kubeconfig is not a symlink`：`~/.kube/config` 是普通文件；切换前先安全保存或移动它。
- 受管 YAML 被 `kubens`/`kubectx` 改过：`ls` 和 `show` 只读展示当前文件；`use`、`ns`、`probe` 或 `backup` 可接管合法修改并更新摘要。结构损坏时，0.5 起可用完整 ID 和可信本地文件执行 `kubenav repair ID --from FILE`，先核对原 context 和救援路径。缺失原件不能修复，改用备份恢复到空目录。
- 旧 zsh 包装函数 `kubenav -e` 和现在的 `kn -e` 都可能让子进程继承 `KUBECONFIG`，独立新开的终端不一定继承。用 `whence -w kubenav` 核对是否仍有旧包装；0.4 二进制拒绝 `-e`。仅在普通终端确认不再需要覆盖后使用 `kn --unset` 或 `unset KUBECONFIG`。要隔离写入，用 `kubenav shell dev`，结束时 `exit`。
- `current` 显示的是库外配置：`KUBECONFIG` 指向配置库之外的路径；`current` 可以读取，但 `ns` 和受管操作需要先切换到受管条目。
- `probe` 显示服务可用、身份检查接口不受支持（旧版 `identity review API unavailable`）：查看 `authentication.attempts` 中各版 `SelfSubjectReview` 的响应。各端点均返回 `404`、`405` 或 `410` 时，身份仍未确认。仅此提示不会导致命令失败，也不能据此判断集群版本或要求更换凭据。
