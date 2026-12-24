# 备份、恢复与降级

**仅限试用过 0.4 开发版的用户**：`d310eae` 等早期开发构建的 v2 会话表缺少文件和进程身份字段，不能直接交给新构建。请退出全部会话，用原开发版执行 `kubenav backup` 导出 v1 归档，再用新构建恢复到新目录并核对 ID；保留原库。正式 0.3.1 库走自动升级。

> 核对基准：2026-12-24 / 0.5.0 V03

## 修复单个损坏条目

若 `show` 报告受管配置损坏，先找回含原 context 的可信本地文件。用完整 ID 执行：

```sh
kubenav repair "$ID" --from ./trusted.yaml
kubenav show "$ID" -o json
```

核对预览中的目标、候选地址、命名空间和救援位置再确认。确认后检查 `configProblem` 已清除、ID 和来源未变。救援副本只是损坏原件，可能含密钥，不要上传或用它整库恢复。旧库因损坏无法打开时，参见[修复命令](../reference/cli/repair.md)。

## 整库备份与恢复

先选不存在的归档路径和新的恢复目录。归档包含凭据，使用私有目录保存。

```sh
work=$(mktemp -d)
kubenav backup "$work/library.tgz"
kubenav restore "$work/library.tgz" --to "$work/restored"
KUBENAV_HOME="$work/restored" kubenav ls -o json
```

确认前核对目标、条目数和外部依赖。恢复后对照原库的 ID、context 和来源；受管绝对路径随目录变化。恢复不会替换全局软链、外部依赖或现有会话。

**从 0.4 回退到 0.3.1**：保留 v2 活动库。若需保留升级后的变更，用新版重新备份；若只需升级前的数据，取库根 `backups/pre-migration-v1-*.tgz` 中对应时点的归档。用旧版 `kubenav restore --to "$work/old" "$archive"` 恢复到空目录，指定 `KUBENAV_HOME="$work/old"` 核对后再切换。旧版要求 `--to` 在归档参数之前。
