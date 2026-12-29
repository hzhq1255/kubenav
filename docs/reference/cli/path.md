# `kubenav path`

> 核对基准：2026-12-28 / 0.6.0 D2a 生效配置和路径查询

`internal/commands/path/command.go` 提供两个入口：无参数时由终端直接调用 `WriteEffective`，在加载偏好和初始化库之前返回；指定目标时通过 `LookupEntries` 读取目录，再按精确匹配的 ID 取路径。

`kubenav path` 原样输出非空 `KUBECONFIG`，包括相对路径、空格和多路径顺序；为空或未设置时输出 `~/.kube/config` 的绝对入口，不解析软链。独立会话内通常是副本路径。

`kubenav path NAME|ID` 只查完整 ID 或区分大小写的唯一精确名称，不按标签模糊搜索。只读打开目录记录，不创建锁、不迁移、不恢复事务、不校验 YAML。文件缺失或内容损坏仍能返回受管绝对路径。找不到、重名或无法安全读取库时失败。

成功 `0`，stdout 仅路径和换行；失败 `1`，诊断仅写 stderr。不交互、不联网。
