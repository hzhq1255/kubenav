---
name: docs-maintenance
description: Keep KubeNav's specification docs in sync with the implementation. Use when a feature, command, flag, exit code, machine protocol, package responsibility or user workflow changes; when asked where documentation lives, how to add a command or module doc, or how to update docs after development; when docs must be checked for stale claims or broken links; and before a release to review the docs diff since the previous tag. Also use before declaring a feature done, since docs are part of the deliverable.
---

# 文档维护

`docs/` 是行为契约的唯一文字来源。开发完成后，把已验证的行为写进对应页面，而不是让代码和文档各说一套。

## 文档地图

| 位置 | 写什么 | 不写什么 |
| --- | --- | --- |
| `docs/README.md` | 读者路径、写作约定、维护顺序 | 具体命令行为 |
| `docs/architecture.md` | 核心域、包职责、依赖方向、用例边界、兼容契约 | 单个命令的参数细节 |
| `docs/coding-rules.md` | 实现方式、安全边界、验证要求 | 对外行为 |
| `docs/reference/cli/<命令>.md` | 一个子命令的语法、行为、输出、退出码、副作用与错误 | 跨命令的重复规则、计划 |
| `docs/reference/modules/<包>.md` | 一个包的职责、边界、不变量、接口与常见改动 | 命令用法、未实现的设想 |
| `docs/guides/<场景>.md` | 用户要完成什么、怎么做、如何验证、常见失败 | 完整错误文案表 |
| `docs/release.md` | SemVer 判定与发布流程 | 功能行为 |

## 先确认事实

写之前先拿到证据，顺序如下：

1. 读实现与现有测试，确认真实分支和边界。
2. 用 `kubenav --help`、`kubenav COMMAND --help`、`kubenav __command_metadata commands|flags CMD` 核对命令注册和选项。
3. 需要实际输出时，在临时 `HOME` / `KUBENAV_HOME` 里跑，不读写真实用户配置。
4. 区分“已实现并验证”“实现但未验证”“计划中”。只有第一种能写进契约页。

帮助文案可能滞后或只列部分行为，不能替代读代码。机器协议（`__complete`、`current --prompt`、`__kn_env`）要单独核对字段与顺序。`kn -e` 是 zsh 快捷入口，0.4 二进制拒绝 `kubenav -e`。

## 改动与文档的对应

| 改动 | 必须更新 |
| --- | --- |
| 新增或修改子命令、选项、退出码、stdout 格式、副作用 | `docs/reference/cli/<命令>.md`；在 `docs/reference/README.md` 标为 ✅；用法变化时同步 `README.md` |
| 命令新增拒绝条件、兼容旧值或回退路径 | 对应契约页的「错误与边界」；影响跨版本时同步架构的兼容契约 |
| 包职责、依赖方向、写入或锁边界变化 | 先改 `docs/architecture.md`，再同步 `docs/reference/modules/<包>.md` |
| 新增包或拆分命令包 | `docs/reference/README.md` 的模块/命令表；`architecture.md` 的包职责与命令归属 |
| 用户工作流变化（旧做法不再正确） | 更新或新增 `docs/guides/` 页面，并登记到 `docs/guides/README.md` |
| 机器协议、持久化格式、备份格式变化 | 契约页 + `architecture.md` 兼容契约 + `CHANGELOG.md` |
| `internal/protocol` 的字段投影与 Schema | `docs/reference/modules/protocol.md` 和对应的 CLI 契约 |
| `internal/commands`、`internal/cli`、`internal/commands/<命令>` | 根注册和共用参数规则分别见 `modules/commands.md`、`modules/cli.md`；具体命令的源码职责和用法合写在 `docs/reference/cli/<命令>.md` |
| 纯修复，行为不变 | 只需 `CHANGELOG.md`；除非原文档描述有误 |

不确定是否算“行为变化”时，按用户可观察的输出、退出码、文件状态和兼容性判断。

## 发布前增量维护

每次发版按 [release](../release/SKILL.md) 确认上一正式标签 `prev`，以该标签到当前 `HEAD` 的 diff 做增量复核；权威发布门禁见 [`docs/release.md`](../../../docs/release.md#知识库同步门禁)。

```sh
git diff --name-status "$prev"..HEAD
python3 .agents/skills/docs-maintenance/scripts/release_diff.py --from "$prev"
python3 .agents/skills/docs-maintenance/scripts/check_docs.py
```

`release_diff.py` 单列 `skills/kubenav/` 变更，按 [Skill 同步门禁](../../../docs/release.md#skill-同步门禁)复核。脚本只收集证据，语义仍由人判断。

按 diff 区域判断：

| 变更区域 | 复核重点 |
| --- | --- |
| `internal/commands`、`internal/cli` 的参数、输出、选择器或 `internal/tui` 的全屏交互 | `docs/reference/cli/*`、对应模块契约；界面规则变化同步 `docs/design.md` |
| `internal/activation`、`internal/probe`、`internal/importing`、`internal/environment`、`internal/storage`、`internal/kube`、`internal/backup`、`internal/interaction`、`internal/presentation`、`internal/ui/completion`、`internal/common/*` | `docs/architecture.md` 和对应 `docs/reference/modules/*` |
| 用户工作流、新增场景或旧做法不再正确 | `docs/guides/*` 和 `docs/guides/README.md` |
| 新增、删除命令、模块或页面 | `docs/reference/README.md`、`docs/README.md`、索引和相对链接 |
| 仅内部重构、构建或测试改动，无行为变化 | 在交付说明中写明「无需更新契约」，不能默认跳过 |

复核结果至少说明：

- 本次 diff 涉及哪些代码区域；
- 对应更新了哪些 docs 页面；
- 没有更新时，为什么用户可观察行为没有变化；
- `check_docs.py` 的实际结果。

`check_docs.py` 只检查链接、索引和核对基准，不能判断语义是否正确；命令、选项、输出和退出码仍要对照实现与测试。代码有变化但 docs 没有变化时，明确指出缺口，不要为了“有 docs diff”而写空泛页面或把计划写进契约。

## 审计现有页面

页面写得完整不代表写得正确。逐页审计时按下面的顺序核对，不要只读页面本身：

1. **语法与解析**：核对目标前后选项、`--` 分隔符和 `run` 的子命令参数边界。
2. **选项集合**：`--help`、`__command_metadata flags` 与注册表是否一致；只在机器协议中保留、故意不出现在帮助里的选项有没有说明。
3. **退出码**：逐个确认可达路径（成功、业务失败、参数错误、取消）。实现没有取消路径时，不要凭空写一个取消码；反过来，有取消路径就要写清怎么触发。
4. **输出**：人读字段的顺序、机器输出的字段数量和顺序、空值与默认值。
5. **副作用与失败残留**：写了哪些文件或记录，失败时是否留下部分状态。
6. **兼容**：旧值、旧字段、旧顺序是否仍被接受，页面有没有把“当前默认”说成“唯一取值”。
7. **索引与核对基准**：状态是否准确、链接是否有效、基准提交是否还能对应。

只修正确有证据的错误，不做措辞重写。页面本身正确时，说明核对过哪些实现位置即可。

## 契约页模板

```markdown
# `kubenav <命令>`

> 核对基准：YYYY-MM-DD / `main@<短提交>`

一句话说明这个命令改变什么、不改变什么。

## 语法

（命令形式、选项表；注明选项与位置参数的顺序要求）

## 作用域

（影响全局、当前会话还是共享条目；跨命令共同语义链接到架构页）

## 行为

（分支、候选来源、回退与取消；按可观察结果写）

## 副作用

（写入哪些文件、保留哪些字段、失败时是否留下部分状态）

## 输出与退出码

| 情况 | 输出 | 退出码 |
| --- | --- | --- |

## 错误与边界

（拒绝条件、摘要不匹配、并发变化、已知限制）

## 相关文档

（架构章节、相邻命令、场景手册）
```

## 模块页模板

```markdown
# `internal/<包>`

> 核对基准：YYYY-MM-DD / `main@<短提交>`

## 职责

| 负责 | 不负责 |
| --- | --- |

## 布局或不变量

（目录、权限、ID、摘要、锁顺序等长期约束）

## 接口

（调用方依赖的能力，不列具体实现）

## 常见改动

| 改动 | 约束 |
| --- | --- |

## 验证

（相关测试命令与旧样例要求）

## 相关文档
```

## 手册模板

按「场景 → 可直接执行的步骤 → 验证命令 → 常见失败」组织。至少明确一步“怎么确认生效”，并写清只影响当前终端还是共享状态。

## 索引与状态

- `docs/reference/README.md` 的命令表和模块表就是覆盖清单。写完一页把 ⏳ 改成 ✅，并检查链接指向真实文件。
- 新增页面必须同时登记到索引；没有索引的页面视为孤儿。
- 每页顶部的「核对基准」在行为变化时更新，不要只看文件修改时间。

## 校验

```sh
python3 .agents/skills/docs-maintenance/scripts/check_docs.py
```

脚本检查：契约页与手册是否都登记在索引、相对链接是否可解析、每页是否有核对基准。它不判断内容是否正确，语义仍需对照代码。

涉及命令的改动，再核对一次：

```sh
kubenav --help
kubenav __command_metadata commands
kubenav __command_metadata flags <命令>
```

## 边界

- 不复制架构规则表。契约页链接过去，避免两处规则漂移。
- 不记录未验证的推断，不把“应该会”写成“会”。
- 不把计划、待办和讨论写进契约页；这些放 `.agents/specs/`。
- 人读表格和措辞不是稳定解析格式；需要机器读取时写清字段和顺序。
- 只改与本次行为变化相关的页面，不顺带重写无关文档。
