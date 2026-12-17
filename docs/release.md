# 版本与发布

KubeNav 使用[语义化版本](https://semver.org/lang/zh-CN/) `MAJOR.MINOR.PATCH`，标签格式为 `vMAJOR.MINOR.PATCH`。本文规定版本判定、更新日志和发布流程。

## 版本判定

当前仍处于 `0.x`：不兼容变更提升 `MINOR`，兼容的功能提升 `MINOR`，修复提升 `PATCH`。进入 `1.0.0` 后按标准规则：不兼容提升 `MAJOR`，兼容功能提升 `MINOR`，兼容修复提升 `PATCH`。

判定以[兼容契约](architecture.md#兼容契约)为准，至少覆盖：

| 变更 | 版本影响 |
| --- | --- |
| 破坏 CLI 参数、退出码语义、`__complete`/`current --prompt`/`path` 输出格式 | 不兼容 |
| 破坏库布局、SQLite 结构、备份归档、事务恢复或摘要规则 | 不兼容 |
| 破坏 zsh 插件协议或受支持插件/二进制组合 | 不兼容 |
| 新增命令、选项、兼容的输出字段或平台 | 兼容功能 |
| 仅修复、文案或文档 | 修复 |

同一版本可以有多个修复；不确定时按影响面更大的类别判定，并在更新日志中写明。

## 更新日志

`CHANGELOG.md` 是发布的唯一说明来源：

- 每个行为变更在 `[Unreleased]` 下记录，分类使用 `新增`、`变更`、`修复`、`废弃`、`移除`、`安全`。
- 发布时把 `[Unreleased]` 改为 `[X.Y.Z] - YYYY-MM-DD`，并在顶部保留新的空 `[Unreleased]`。
- 条目写用户可观察的行为，不写内部实现细节；兼容性或迁移要求要明确。
- Release 工作流按标签读取对应版本段落作为发布说明，段落缺失会让发布失败。

## 测试门禁

按[测试规范](testing.md#交付与发布)核对待发布提交的原生矩阵、完整 E2E 批次和历史兼容证据。检查覆盖率摘要及回退原因；覆盖率告警本身不阻断发布。测试失败、必跑场景跳过、关键兼容性未验证或评审仍有 P0/P1 时不得打标签。

## 知识库同步门禁

凡包含命令、选项、退出码、机器协议、副作用、包职责或用户工作流变化的发版，必须按上一个发布标签到当前 `HEAD` 的 diff 复核 `docs/`：

```sh
prev=$(git describe --tags --abbrev=0)
git diff --name-status "$prev"..HEAD -- cmd internal kubenav.plugin.zsh README.md CHANGELOG.md docs
```

需要可重复的纯文本报告时，运行：

```sh
python3 .agents/skills/docs-maintenance/scripts/release_diff.py
```

脚本按 `terminal` / `code` / `docs` / `tests` 分组列出变更并打印复核提示；它不判断语义，也不会因为缺少 `docs/` diff 直接失败。

按 diff 区域核对：

| 变更区域 | 至少更新 |
| --- | --- |
| `internal/terminal` 的 CLI 参数、输出、选择器或 TUI | `docs/reference/cli/*`；界面规则变化同步 `docs/design.md` |
| `internal/commands/*`、`internal/catalog`、`internal/managed`、`internal/library`、`internal/kube`、`internal/backup`、`internal/localfs` | `docs/architecture.md` 和对应 `docs/reference/modules/*` |
| 用户使用方式或新增场景 | `docs/guides/*` |
| 新增、删除命令、模块或页面 | `docs/reference/README.md`、`docs/README.md`、索引和相对链接 |
| 仅内部重构、无行为变化 | 在 PR 或发布记录中说明「无需更新契约」，不能默认跳过 |

最后运行：

```sh
python3 .agents/skills/docs-maintenance/scripts/check_docs.py
```

`check_docs.py` 只校验链接、索引和核对基准，不能代替 diff 复核。行为变化未同步对应知识库时，**不得创建发布标签**。

## 发布流程

PR CI 用 `tests/package.sh` 在 Linux 构建四份候选归档，各目标平台解包后执行隔离 zsh 测试。E2E 使用固定的 0.3.1 源码构建历史基线。标签工作流复用同一打包脚本；正式发布后仍需核对实际归档和校验和。

1. 在 `main` 上确认 CI 通过，工作区干净，满足[测试门禁](#测试门禁)。
2. 按上文判定版本号，更新 `CHANGELOG.md` 并提交。
3. 按[知识库同步门禁](#知识库同步门禁)复核上一个发布标签到 `HEAD` 的 `docs/` diff，并运行检查；未通过时不要继续。
4. 在 `main` 的最新提交上创建附注标签：

   ```sh
   git tag -a v0.2.0 -m "KubeNav 0.2.0"
   git push origin v0.2.0
   ```

5. 标签推送触发 `.github/workflows/release.yml`：Linux Runner 以 `CGO_ENABLED=0` 交叉构建 `linux/darwin` × `amd64/arm64`，生成校验和，发布 GitHub Release。各平台原生测试和 Race 在 CI 独立执行。
6. 检查发布页：四个归档、`checksums.txt` 和发布说明均存在，并与标签对应。

## 自动化边界

工作流负责构建、打包、校验和与发布说明；版本号、更新日志和标签由维护者决定。已发布的标签和 Release 不移动、不覆盖；需要修正时提升 `PATCH` 重新发布。
