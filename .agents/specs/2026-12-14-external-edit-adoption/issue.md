---
type: Work Item Issue
title: "v0.1.1：受管配置外部修改改为静默接管"
---

# v0.1.1：受管配置外部修改改为静默接管

- ID：`2026-12-14-external-edit-adoption`
- 状态：completed
- 需求记录日期：2026-12-14。
- 关联：[Plan](plan.md)、[Task](task.md)。

## 事实、现象与影响

- `kubens`、`kubectx`、`kubectl config set-*` 等工具会直接改写 `KUBECONFIG` 指向的文件。全局默认 `~/.kube/config` 是受管 YAML 的软链，因此这些写入会落到 `configs/<id>.yaml`。
- 当前任何外部写入都会改变受管 YAML 的 SHA-256，摘要与目录记录不一致后：
  - `ls`/`show` 显示「配置无效」；
  - `use`、`ns`、`probe` 拒绝；
  - `backup`、`rm`、`import --refresh` 也拒绝；
  - 重新导入被判定为 `identical` 跳过；
  - `current` 仍读取手改文件。
- 结果是条目被锁死：没有受支持的原位修复入口，只能依赖编辑前的备份。对 `kubens` 这类日常工具来说，代价明显过高。
- 实测：`kubens team-a` 后摘要变化，`kubenav ns team-b` 报 `managed entry changed outside kubenav`；`rm` 报 `cannot stage existing config: managed config digest mismatch`；`import --refresh` 同样失败。

## 期望行为

受管 YAML 以磁盘上的当前内容为准；外部修改不再作为错误。

- 当 KubeNav 需要读取某个条目时，如果摘要不一致，但文件仍是合法单 context 配置且 context 与条目一致：静默更新目录摘要（接管），继续执行。不再输出「外部已修改」「配置无效」。
- `use`/`-e` 切换前给一行中性提示，例如「配置已更新，切换将使用当前文件」，不要求确认、不阻断。
- `ns` 在接管后的当前文件上写入目标 namespace，覆盖外部改名；成功后更新摘要。
- `ls`、`show`、`probe`、`backup`、`rm`、`import --refresh` 在接管后正常工作。
- 只有文件无法解析、context 不匹配或引用失效等真实配置错误才失败，并提示重新导入/恢复，不再使用 `managed entry changed outside kubenav` 文案。
- 摘要的定位保持不变：变化检测，不是安全边界；不新增加密、签名或冲突合并。

## 非目标

- 不新增 `repair` 子命令；接管在读取路径内完成。
- 不改变库布局、SQLite schema、备份 v1 格式或 zsh 协议。
- 不保证外部写入与 KubeNav 同时写文件时的强一致；并发变化仍以明确错误要求重试。
- 不接管损坏的 YAML、缺失 context 或多 context 文件。

## 验收

在隔离库中执行 `kubens team-a` 后：

- `kubenav ls` 不再显示「配置无效」；
- `kubenav use` 成功并输出提示；
- `kubenav ns team-b` 成功，文件命名空间变为 `team-b`；
- `kubenav probe`、`kubenav backup`、`kubenav rm` 不再因摘要拒绝；
- `kubenav current` 行为不变；
- 旧库、旧备份和现有 CLI/退出码保持兼容。

关联：[Plan](plan.md)、[Task](task.md)。
