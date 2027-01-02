# KubeNav 开发指南

适用于整个仓库。对外行为先看 [README](README.md)，修改前阅读[架构设计](docs/architecture.md)和[编码规则](docs/coding-rules.md)。`.agents/specs/` 保存工作项的需求、方案和验收记录；长期架构与编码约定维护在 `docs/`。

## 改造与维护流程

1. **先查基线。** 设计方案前按[知识库维护流程](docs/README.md#改造与维护流程)定位受影响的命令、模块及共享调用方，阅读相应契约、测试规范和相关历史回归。核对文档版本与目标代码；遇到冲突先查证。
2. **界定改动。** 按[变更完整性](docs/coding-rules.md#变更完整性)明确允许变化、必须保留、禁止破坏的边界及验证方法。跨入口改造、版本专项和兼容性变更在工作项中记录，方案评审后再实施；小修复可在现有任务说明中简述。
3. **对照验证。** 修复先复现，改造先固定现有行为的回归证据。按影响范围验证成功、失败和取消后的状态。需要独立评审时，审阅者从契约和真实调用方核对保留项，指出遗漏与未验证项。
4. **交付回写。** 同步已验证的行为和长期约束。每次交付都按[Skill 同步门禁](docs/release.md#skill-同步门禁)分别核对用户使用 Skill（`skills/kubenav/`）与项目维护 Skill（`.agents/skills/`）。有影响就同步并验证，无影响说明依据。原型、方案和未验证结论不得替换现行契约或回归基线。

## 修改代码

- **先查复用，再改逻辑。** 按[复用检查](docs/coding-rules.md#复用检查)追到现有实现和所有入口。能复用就直接调用；确有差异时，先在工作项写明依据、无法复用的部分及验证方法，再修改或新增逻辑。缺少依据时暂停实现。评审时按同一清单核对。

- `cmd/kubenav` 只保留 `main.go`，调用 `commands.Execute`。`internal/commands` 根包通过 `settings` 解析路径和加载语言，通过 `wiring` 取得用例，绑定命令和全屏依赖。`internal/tui` 管理全屏事件、交互状态和绘制，不依赖命令、机器协议或存储。业务用例按职责组织，不要求对应子命令。
- `internal/commands` 注册全部公开命令，子命令在 `commands/<命令名>` 处理参数、用例调用与输出。命令不直接依赖存储，子命令不依赖根包、其他命令、`settings` 或 `wiring`。仅 `commands/tui` 可直接依赖全屏包。`internal/cli` 提供共用声明和语法错误；`cli/output` 解析输出格式、分流并检查写入，`cli/view` 负责人读排版。菜单、预览和提示完整写出后才能读取依赖它的答案。按命令契约处理结果写错和短写，不能因通知失败重试提交。
- CLI 和 TUI 复用同一用例；新交互用结构化数据，别借用 CLI 参数或输出。需要用户确认的操作先预览，确认后在锁内复核写入条件。
- `interaction` 负责两端共用的交互步骤与业务数据展示，不依赖命令、屏幕、机器协议或存储。具体输入和绘制留在各自入口。
- `protocol` 负责机器字段投影、JSON/YAML 编码与离线 Schema。参数识别、帮助和诊断由 CLI 处理；业务包不依赖机器输出类型。
- `presentation` 保存 CLI 和全屏共用的呈现规则。`ui/completion` 负责本地路径补全，只有 `cli/console` 和 `tui` 直接使用。`common/i18n` 和 `common/render` 供界面翻译和排版，领域包不得依赖这些界面能力。中文译文集中在 `zh.go`，固定模板先翻译再填值。`common/localfs` 只处理路径与目录同步。
- `common/errs` 分开保存公开诊断和底层原因。按主错误身份判定状态，`interaction` 选择安全说明，界面按语言呈现。禁止把未审核的错误、凭据或配置内容作为公开参数。
- `environment/model` 只依赖标准库，定义唯一的条目模型。`environment` 负责查询、编辑和外改接管；`storage` 不得反向依赖环境用例。只读检查不得接管摘要。
- `importing` 负责来源、去重、导入、刷新、修复与 SSH。事务成功后按预览顺序返回实际写入的 ID，界面不能靠名称或脱敏字段推断。
- 跨模块的业务调用走 Go 接口，调用方只依赖所需能力；具体实现不作为用例接口返回，预览和结果用值类型。
- `activation` 管理生效配置、切换、命名空间、删除引用和隔离会话。需要两把锁时先取默认锁再取库锁。进程标准流和退出码留在终端层。zsh 插件只提供补全与可改名的 `kn`，保留已有命令和补全。
- 活动库布局、受管 YAML、SQLite 和事务恢复由 `storage` 管理；`backup` 负责编排备份和恢复、校验版本化归档。保留稳定 ID、摘要检查和旧库、备份兼容性。
- 源码和测试注释默认用简体中文。检查用户文案的中英文；zsh 数据协议和持久化字段不翻译。
- `skills/kubenav/` 是面向编码代理的使用说明与评测；命令、选项、机器协议或安全边界变化时同步更新。按 [Skill 测试流程](skills/kubenav/TESTING.md) 验证，新产物写入根目录 `workspace/kubenav/`，`skills/kubenav/workspace/` 仅留历史脱敏归档。
- 在读取边界校验外部输入，预览、日志和错误不带凭据。导入和探测不执行 kubeconfig 中的外部认证程序。

## 文档

- `docs/` 分层维护：长期约束写在[架构设计](docs/architecture.md)和[编码规则](docs/coding-rules.md)；子命令与模块的行为契约在 `docs/reference/`；面向使用场景的步骤在 `docs/guides/`。入口见 [docs/README.md](docs/README.md)。
- 命令、选项、退出码、机器协议、副作用或包职责变化时，同步对应契约页和[规格契约索引](docs/reference/README.md)；用户工作流变化时增补场景手册。契约写已验证的行为，计划留在 `.agents/specs/`。
- 每页维护「核对基准」；不要复制架构规则表，链接过去避免两处漂移。交付前运行 `python3 .agents/skills/docs-maintenance/scripts/check_docs.py`。

## UI 设计规范

- 所有人类可读的 CLI 输出、选择器、预览/确认、错误与全屏 TUI 遵循[终端界面设计规范](docs/design.md)。新增或修改界面前先读该规范，按模式复用组件，不另造样式。
- 机器协议（`__complete`、`__command_metadata`、`current --prompt`、`current --get-*`、`path`）、结构化输出和子进程标准流不受 UI 样式影响。
- 设计变更需要覆盖 60/80/120 列、CJK、空值、非 TTY 和 `NO_COLOR`；只改样式的改动也要补相应布局测试，不能用同版本自测代替机器协议对照。

## 版本与发布

- 所有版本（含 PATCH）按[架构治理门禁](docs/release.md#架构治理门禁)复核上一正式标签到候选提交的全部差异。专项未完成时暂停发布。
- 行为变化记入 `CHANGELOG.md` 的 `[Unreleased]`。发版按 [release](.agents/skills/release/SKILL.md) 和[版本策略](docs/release.md#发布策略)执行。未经授权或必检未通过不得发版，已发布的标签和产物不可覆盖。

## 验证与交付

- 版本规格冻结后，经授权创建或复用一张 GitHub 跟踪 Issue，按规格验收编号列清单，在规格中回链。分批验证后同步进度、提交和 PR；验收标准及详细证据保存在 `.agents/specs/`。只有具备对应验证证据的项目才能勾选。

- 按 [quality-engineering](.agents/skills/quality-engineering/SKILL.md) 选择检查。需[架构评审](.agents/skills/architecture-review/SKILL.md)时在提交前完成，P0/P1 必须清零。
- 开发、修复和评审按[测试规范](docs/testing.md)选择验证层级，缺陷修复补回归证据，核对覆盖率回退并报告实际结果。用临时 HOME、测试库和模拟依赖，避免接入真实配置、已安装插件或内部环境。
- 按[变更完整性](docs/coding-rules.md#变更完整性)核对受影响的入口、共享逻辑、旧数据和失败路径。格式与协议改动按[兼容契约](docs/architecture.md#兼容契约)验证，不能用同版本自测代替。
- 如果变更涉及包职责或长期兼容规则，同步更新 `docs/`；如果对外用法改变，同步核对 README、命令帮助和受影响的 zsh 入口。
