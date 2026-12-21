# KubeNav Skill 使用文档拆分

目标：`0.4.1`（PATCH）· 已完成本地验证，未发布。调整 `skills/kubenav/` 的文档组织，便于代理按任务读取。

## 2026-12-21 范围冻结

冻结 F01、D01、D02、D03。D01 交付[本机性能记录](performance.md)，保留现有 SQLite 校验逻辑。其余三项的交付范围如下，验证证据见[评审记录](review.md)。D04 暂缓，未冻结模型行为评测基线。

- 保留 `references/installation.md`，新增 `usage.md`、`machine-output.md`、`safety.md` 和 `troubleshooting.md`，分别承接使用场景、机器协议、安全与恢复、排障。
- `SKILL.md` 保留适用条件、命令速查、关键安全限制和按场景选择引用的说明。共享写入与隔离操作的区别须在正文可见。
- D02：`oh-my-posh.md` 提供 Bash 和 zsh 的动态提示符示例。D03：安装说明覆盖原生 zsh、Oh My Zsh、升级备份和卸载。D04 暂缓。

验收：按[评测流程](../../../skills/kubenav/TESTING.md)执行 L1/L2，确认独立复制正文及引用目录后链接可用、示例与 CLI 契约一致，原有场景的判断依据完整。
