# 版本与发布

> 核对基准：2026-12-28 / 0.6.0 B5 探测与连接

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

## 发布策略

按上一正式标签到候选提交的**全部差异**确定版本和检查范围。每个版本都要经过[架构治理门禁](#架构治理门禁)，再按兼容性和风险选择流程。新增功能或不兼容变更不能以补丁名义发布。

| 版本 | 发布前要求 |
| --- | --- |
| PATCH（含 `0.x`、`1.x` 及以后） | 必做 `make test` 和[文档核验](#知识库同步门禁)。逐项对照[补丁追加检查](testing.md#补丁追加检查)，合并所有命中项。高风险或影响边界无法确定时走严格流程。 |
| MINOR、MAJOR | 严格流程：路线图与规格验收、完整测试与架构评审、文档及 Skill 核验、独立 PR 审阅、PR 和最终主线 CI 全部通过。 |

补丁按实际需要补充规格和验收记录。未触发独立审阅时，在授权和分支保护允许的前提下可直接推送 `main`。已创建的 PR 仍须处理审阅意见，遵守仓库保护规则。CI 继续自动运行；仅等待本次要求的检查，未触发完整 CI 时无需等待无关作业。发现实际回归要重新判定影响范围。

每次记录候选 SHA、版本理由、命中的检查、结果和未验证项。任一必检失败、跳过、证据缺失或仍有 P0/P1 均阻断。候选变化后复核增量，只复用仍适用的证据。两种流程共用更新日志、授权、标签和发布产物验收规则。

## 架构治理门禁

PATCH、MINOR、MAJOR 均按 [architecture-governance](../.agents/skills/architecture-governance/SKILL.md) 评估。对上一正式标签和候选 SHA 做一次完整比较，合并多个 PR 的影响。轻量评估不要求所有补丁都做完整架构评审。

以下任一条件触发专项治理，暂停发布：

- **规模**：涉及至少 5 个生产 Go 包、至少 15 个生产文件，或生产代码新增与删除合计至少 1,000 行。按 `cmd/`、`internal/` 下生产 Go 文件及根目录 `kubenav.plugin.zsh` 统计，插件不计包数；移动按旧路径删除、新路径新增计算。测试、文档、评测归档不计入规模。
- **领域或文件增长**：受影响生产 Go 包的总行数、文件数或单个文件行数从基线未达标变为达到[职责复审阈值](#职责复审阈值)。任一指标新命中即触发，哪怕本次只增加一行。
- **职责与安全**：生产包增删迁移、跨包职责或写入所有权变化、重复或冲突的业务规则、关键一致性与兼容边界缺乏安全证据，或存在未关闭的架构 P0/P1。检查完整差异，包含脚本未统计的路径。

记录基线、候选 SHA、统计结果、命中原因和结论。只有「无需专项」或有对应评审及验证证据的「治理完成」可继续。超限时可收缩范围，或逐项证明联动必要性并完成专项评审；不强制拆包。证据缺失、治理未完成或仍有 P0/P1 时禁止创建或推送标签。基线或候选变更后重新评估。

### 职责复审阈值

| 检查对象 | 达到任一项即复审 | 主要判断 |
| --- | --- | --- |
| 单个领域或模块 | 2,000 行或 15 个生产 Go 文件 | 是否混入独立变化的业务规则、状态所有者或交互入口 |
| 单个生产 Go 文件 | 500 行 | 是否混合多种职责，可否先在包内分文件 |

脚本按 Go 包目录统计全部生产源码，包含注释、空行和各平台实现，排除 `*_test.go`、`testdata`、`vendor` 以及以 `.` 或 `_` 开头的路径。子包单列。同一领域跨包时，维护者按实际归属合计文件数与行数，记录口径并按同一阈值比较，避免靠移动文件规避复审。

基线已超限且候选仍超限的受影响项列为「存量复核」。每次核对本次改动是否扩大职责、引入新依赖或改变一致性边界；有变化或无法证明安全时进入专项。边界未变可引用已有评审并补充本次判断，存量数字本身不重复触发专项。

复审记录包含规模、职责、调用方、状态与事务归属，以及**保留、包内分文件或拆包**的选择和理由。纯翻译表可说明后保留；拆包须有独立变化原因、清晰接口和可验证的收益。禁止为满足行数拆散同一事务或复制规则。

## 更新日志

`CHANGELOG.md` 是发布的唯一说明来源：

- 每个行为变更在 `[Unreleased]` 下记录，分类使用 `新增`、`变更`、`修复`、`废弃`、`移除`、`安全`。
- 发布时把 `[Unreleased]` 改为 `[X.Y.Z] - YYYY-MM-DD`，并在顶部保留新的空 `[Unreleased]`。
- 条目写用户可观察的行为，不写内部实现细节；兼容性或迁移要求要明确。
- Release 工作流按标签读取对应版本段落作为发布说明，段落缺失会让发布失败。

## 测试门禁

以下为严格流程要求。补丁执行基础项和命中的专项检查；触发完整 CI 时按本节核对。

按[测试规范](testing.md#交付与发布)核对待发布提交的四平台交叉构建、Linux amd64 运行测试、完整 E2E 批次和历史兼容证据。检查覆盖率摘要及回退原因；覆盖率告警本身不阻断发布。测试失败、必跑场景跳过、关键兼容性未验证或评审仍有 P0/P1 时不得打标签。

## PR 审阅门禁

适用于严格流程和触发独立审阅的补丁。其他补丁已有 PR 时仍须核对讨论和变更请求，无需补做独立审阅。

PR 记录验收 ID、实际本地验证命令、结果及对应提交。独立审阅者对具体问题在 diff 的文件和行上发起讨论，说明影响及复现条件。修复者在原串回复修复提交和复测结果；原审阅者复核确认后才解决。代理审阅注明代理身份，同一账号代发不等于 GitHub 独立批准。人工提出的问题须等原审阅者确认。

合并前核对最新 PR 提交；打标签前，从上一正式标签到候选提交核对所有关联 PR，包括已合并的 PR。逐一分页读取讨论串，例如将 `PR` 设为待查编号：

```sh
gh api graphql --paginate -F number="$PR" -f query='
query($number:Int!, $endCursor:String) {
  repository(owner:"hzhq1255", name:"kubenav") {
    pullRequest(number:$number) {
      headRefOid reviewDecision
      reviewThreads(first:100, after:$endCursor) {
        pageInfo { hasNextPage endCursor }
        nodes { id path line isOutdated isResolved }
      }
    }
  }
}' --jq '.data.repository.pullRequest'
```

记录每个 PR 的审阅提交、复核结论和未解决数。对已解决的人工讨论，逐串核验并记录原审阅者的确认回复或复审链接，缺少确认依据不得放行。`isResolved: true` 只表示讨论已关闭，`reviewDecision` 为空不代表批准。

有 `isResolved: false`（包括已过时的行）、未撤销的变更请求、缺少本次要求的审阅或本地证据、关联范围不明或查询不完整，均不得合并或打标签。CI 通过不能代替讨论确认，讨论清零也不代表已获发版授权。

## 知识库同步门禁

每次发版都要确认上一个正式发布标签，按该标签到候选 `HEAD` 的差异复核 README、帮助、`docs/` 和更新日志。严格流程或影响 Skill 的补丁另执行 [Skill 同步门禁](#skill-同步门禁)：

```sh
prev=$(git describe --tags --abbrev=0 --match 'v[0-9]*')
git diff --name-status "$prev"..HEAD
```

需要可重复的纯文本报告时，运行：

```sh
python3 .agents/skills/docs-maintenance/scripts/release_diff.py --from "$prev"
```

脚本分组列出变更并打印复核提示。文件列表只用于定位，仍需对照实现与测试核对内容。

按 diff 区域核对：

| 变更区域 | 至少更新 |
| --- | --- |
| `internal/terminal` 的 CLI 参数、输出、选择器或 TUI | `docs/reference/cli/*`；界面规则变化同步 `docs/design.md` |
| `internal/commands/*`、`internal/activation`、`internal/probe`、`internal/importing`、`internal/environment`、`internal/storage`、`internal/kube`、`internal/backup`、`internal/localfs` | `docs/architecture.md` 和对应 `docs/reference/modules/*` |
| 用户使用方式或新增场景 | `docs/guides/*` |
| 新增、删除命令、模块或页面 | `docs/reference/README.md`、`docs/README.md`、索引和相对链接 |
| 仅内部重构、无行为变化 | 在 PR 或发布记录中说明「无需更新契约」，不能默认跳过 |

最后运行：

```sh
python3 .agents/skills/docs-maintenance/scripts/check_docs.py
```

`check_docs.py` 只校验链接、索引和核对基准，不能代替 diff 复核。行为变化未同步对应知识库时，**不得创建发布标签**。

## Skill 同步门禁

逐项对照同一范围的变更，核对 `skills/kubenav/`：

- 命令、参数、退出码、机器协议、副作用、作用域和安全边界：检查 `SKILL.md` 的指令和示例。
- 安装、平台、插件和工作流：检查 `references/` 及正文引用。
- 操作步骤或判断依据变化：检查 `evals/evals.json` 的场景与断言，按需更新数据集版本、检查规则和 `TESTING.md`。

触发本节时执行[评测流程](../skills/kubenav/TESTING.md)的 L1/L2。CI 运行以下结构校验和校验器单测：

```sh
python3 .agents/skills/skill-eval/scripts/check_suite.py skills/kubenav .agents/skills/release
python3 -B -m unittest discover -s .agents/skills/skill-eval/tests -v
```

在 PR 或发布记录中列出同步文件或无需修改的依据。缺少必要同步、未完成复核或必检失败时不得打标签。L3 模型行为回归单列实际结果或未运行原因，不能用静态检查代替；同时分发 Skill 时还须完成 L4 分发冒烟。

## 发布流程

PR 和主线 CI 用 `tests/package.sh` 在 Ubuntu amd64 构建四份候选归档，逐一解包、检查可执行位和 `GOOS`、`GOARCH`，用 Linux amd64 产物执行隔离 zsh 测试。其余三份归档不在 CI 中运行。E2E 使用固定的 0.3.1 和 0.4.1 源码，核对 0.4.0 等价范围。按[执行指南](../tests/README.md)复核适用的扫描与性能结果；要求安全检查时，失败或缺失均阻断。标签工作流复用同一打包脚本；正式发布后仍需核对实际归档和校验和。

1. 按 [release Skill](../.agents/skills/release/SKILL.md) 和[发布策略](#发布策略)确定版本及必检项，更新 `CHANGELOG.md`。按授权提交、推送；走 PR 时先核对适用的[审阅门禁](#pr-审阅门禁)再合并。
2. 对最终候选执行文档核验和选定的全部检查。需 CI 时核对对应候选 SHA；严格流程必须核实合并后的 `main` CI。
3. 确认工作区干净、本地与远端 `main` 均为候选 SHA，本地和远端均无目标标签。提交、推送和发布分别核对授权。
4. 在 `main` 的最新提交上创建附注标签：

   ```sh
   git tag -a v0.2.0 -m "KubeNav 0.2.0"
   git push origin v0.2.0
   ```

5. 标签推送触发 `.github/workflows/release.yml`：Linux Runner 以 `CGO_ENABLED=0` 交叉构建 `linux/darwin` × `amd64/arm64`，生成校验和，发布 GitHub Release。Go 测试和 Race 在 Ubuntu amd64 CI 独立执行。
6. 检查发布页：四个归档、`checksums.txt` 和发布说明均存在，并与标签对应。

## 自动化边界

工作流负责构建、打包、校验和与发布说明；版本号、更新日志和标签由维护者决定。已发布的标签和 Release 不移动、不覆盖；需要修正时提升 `PATCH` 重新发布。
