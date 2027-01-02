# KubeNav（K8s 导航）

KubeNav 按 Kubernetes context 管理 kubeconfig。每个条目有独立 ID、分组、标签和描述；同名 context 可以来自不同文件。CLI、终端管理界面和 zsh 集成都使用 `kubenav` 命令。原纯 zsh 插件独立维护在 [zsh-kswitch-plugin](https://github.com/hzhq1255/zsh-kswitch-plugin)。

用 `kubenav --help` 按用途查找命令，用 `kubenav COMMAND --help` 查看参数和匹配规则。例如 `kubenav ls --help` 解释默认标记和探测结果的有效期。

## 安装

支持 macOS 和 Linux。源码构建需要 Go 1.26.12 或更新版本。SQLite 随二进制提供，常规构建无需 C 编译器。SSH 导入需要 OpenSSH 客户端。

构建前用 `go version` 核对实际工具链。Go 1.27 分支请使用 1.27.5 或更新补丁；1.27.0–1.27.4 虽能编译，但缺少安全修复。也可用 `GOTOOLCHAIN=go1.26.12 make install` 选择本版发布工具链。

```sh
git clone https://github.com/hzhq1255/kubenav.git
cd kubenav
make install
```

`make install` 默认安装到 `~/.local/bin/kubenav`，构建成功后才替换目标二进制，不改动 kubeconfig 或 zsh 插件。可用 `make install BINDIR=/path/to/bin` 指定安装目录。没有 `make` 时，可以用 `CGO_ENABLED=0 go build -o "$HOME/.local/bin/kubenav" ./cmd/kubenav`（先创建目录）。

在 `~/.zshrc` 中把 `$HOME/.local/bin` 加入 `PATH`。如需补全和 `kn` 快捷命令，在 `compinit` 后加载插件：

```zsh
export PATH="$HOME/.local/bin:$PATH"
source /path/to/kubenav/kubenav.plugin.zsh
```

使用 Oh My Zsh 时，也可将本仓库放在 `${ZSH_CUSTOM:-$ZSH/custom}/plugins/kubenav` 并加入 `plugins=(... kubenav)`。`kn dev` 等价于 `kubenav use dev`；如有命名冲突，在加载前设置 `KUBENAV_ALIAS=knav`。

**从 0.3 升级**：同步更新插件并重开终端。把 `kubenav dev` 改为 `kubenav use dev`，把 `kubenav -e dev` 改为 `kn -e dev`，帮助改用 `kubenav --help`、`kn -h`。插件不再覆盖 `kubenav` 或管理提示符。

```zsh
kn -e                  # 交互选择，只设置当前 zsh 的 KUBECONFIG
kn --env dev           # 等价于 kn -e dev；子进程继承
kn -e -- -name         # 目标名以连字符开头
kn --unset             # 清除 KUBECONFIG，回到全局默认
```

`kn -e` 直接引用共享受管文件，`ns` 会修改该文件。需要独立副本时用 `kubenav shell` 或 `kubenav run`。详见[切换作用域对照](docs/guides/switch-scope.md)。

```sh
kubenav                               # 在内置选择器中搜索并切换
kubenav use dev                       # 按名称切换；重名时选择具体条目
kubenav use 9abd…                     # 用 show 或 __complete 得到的完整 ID 消除歧义
kubenav shell dev -n team-a           # 独立会话，exit 返回原终端
kubenav run dev -- kubectl get pods   # 仅为这次执行创建副本
kubenav path                          # 当前配置入口；加名称或 ID 查受管路径
kubenav show dev -o json              # 与 ls -o json 中的单条对象一致
kubenav current -o yaml               # 作用域、来源、全局默认、实际值和路径
kubenav current --schema              # 离线查看 JSON Schema，无需配置库
kubenav current                       # 查看实际生效的 context 和来源
kubenav current --get-config-name     # 只输出配置名称
kubenav current --get-context         # 只输出 context 名称
kubenav current --get-user            # 只输出 kubeconfig 的用户引用名
kubenav current --get-cluster         # 只输出 kubeconfig 的集群引用名
kubenav current --get-namespace       # 只输出当前命名空间（未设置时为 default）
kubenav ns                            # 切换当前生效条目的命名空间
kubenav ns team-a                     # 直接切换到指定命名空间
kubenav ls --group dev west           # 按分组过滤，再搜索名称、分组或标签
kubenav ls --tag prod --namespace team # 按标签和生效命名空间过滤
kubenav ls -o json | jq '.[] | .name' # 机器可读列表，适合脚本
kubenav show dev
kubenav edit dev
kubenav tui                           # 打开全屏终端管理界面
```

`use` 和人读 `show` 找不到完整 ID 或名称时，会模糊搜索分组、标签等字段；多项命中时需要选择。`run`、带目标的 `path` 和 `show -o json|yaml` 只接受完整 ID 或区分大小写的唯一精确名称。脚本可先用 `kubenav ls --tag prod -o json` 核对目标，再传完整 ID。

切换选择器会标明「全局默认」或「当前会话」；`*` 标记全局默认，`▌>` 标记键盘焦点。彩色终端用整行底色突出焦点，搜索时高亮命中字符。宽屏把名称、API 地址和上下文排在同一行，窄屏把地址移到列表下方的固定摘要。重名或显示后无法区分的候选加 `#序号`；有问题的配置标为「配置无效」。按 `Tab` 查看可滚动的完整详情，不会提交；再按 `Tab` 返回列表。

导入预览后输入 `y` 写入，直接回车会取消。首次导入不会自动切换全局默认。运行 `kubenav use`，按 `Tab` 看详情，按 `Enter` 切换。切换后核对 API 地址和命名空间；要确认当前终端实际使用的环境，运行 `kubenav current`。独立会话中可在标题对照当前环境和全局默认。

另一终端在菜单打开期间切换了全局默认时，请重新选择。`tui` 在目录按 `Enter` 查看详情，按 `u` 切换。目录按键和进出详情时会更新默认标记；若按 `u` 时才发现默认已变，本次按键只刷新提示，核对后再按 `u`。

直接输入或按 `/` 搜索名称、API 地址、上下文、用户引用、命名空间、分组和标签；`Ctrl-U` 清除搜索，`↑` / `↓` 移动，`Enter` 确认，`Esc` 取消，`?` 查看快捷键。没有可用全屏终端时使用编号菜单：`/关键词` 搜索，`/` 清除，编号只对当前显示的条目有效；完整 ID 不受菜单搜索限制。`q` 或空回车取消。完整 ID 可用 `kubenav show <名称>` 或 `__complete` 获取，不在列表中显示。

`current --get-*` 每次只接受一个选项，成功时输出一行，不带字段标签。`--get-config-name` 对受管配置返回条目名称，对库外配置返回 context 名称。当前 context 未配置用户时，`--get-user` 输出空行；它不会向集群查询实际身份。`--get-namespace` 在未设置命名空间时输出 `default`，适合直接用于提示符。

`ls` 离线显示名称、命名空间、可用性和 API 地址，按需列出分组、标签和上次探测的 Kubernetes 版本。`*` 标记全局默认。配置损坏时显示「配置无效」。可用性参考最近 24 小时内的探测整体结论，失败时显示具体原因。文件被外部修改、没有整体结论或探测已满 24 小时，列表用「上次：…」标出历史结果；没有历史时显示「未知」。查看配置详情用 `kubenav show ID`，重新检查用 `kubenav probe ID`。

`ls` 支持 `--group`、`--tag`、`--namespace`、`--context` 和 `--status` 精确筛选，条件之间以及与搜索词之间都是 AND。`--status` 仍筛选服务状态，所以服务正常但认证失败的条目也能匹配 `--status available`。`ls -o json` 或 `ls -o yaml` 输出稳定的条目数组，字段包含 ID、context、命名空间、来源、探测历史和全局默认标记；空结果输出 `[]`，不会混入提示文字。

首次运行时，KubeNav 会在 `~/.config/kswitch/config.json`（有 `XDG_CONFIG_HOME` 时在其 `kswitch` 子目录）生成默认设置。为了兼容已安装的 Go 版，此目录名不随命令改名：

```json
{
  "language": "zh-CN"
}
```

CLI 和 TUI 共用 `language`：`zh-CN` 为简体中文，`en` 为英文，`auto` 按 `LC_ALL`、`LC_MESSAGES`、`LANG` 中第一个非空值选择。编辑文件后，下次运行即生效。`KUBENAV_HOME` 只切换配置库，不影响语言；库的备份和恢复不会更改此设置。供 zsh 使用的路径、补全和提示符数据不翻译。中文版 `ls --status` 接受中文状态或原英文状态，例如 `kubenav ls --status 未探测`。

在 `kubenav tui` 中，用 `Tab` 或 `←` / `→` 在左侧操作栏和右侧目录之间切换；`↑` / `↓` 移动，`Enter` 打开详情或执行选中的操作。`/` 搜索，`g` 按分组筛选，`s` 按探测状态筛选，`x` 清除筛选。对选中条目按 `e` 编辑、`p` 探测、`u` 切换当前会话或全局默认、`d` 删除。`a` 导入，`b` 备份，`r` 恢复，`?` 看快捷键，`q` 退出。

如果操作后提示无法重新读取配置库，关闭提示，按 `Enter` 重读目录或按 `q` 退出。重读不会重复提交。先核对最新结果，再决定是否重新操作。

在目录中用 `Space` 勾选多个条目，按 `E` 批量修改分组和标签。筛选隐藏的勾选项也会提交，请核对预览中的 ID。`X` 清空勾选，`x` 只清除筛选。

导入时用空格勾选 context。在导入选择和管理信息表单中按 `F1` 可查看完整目标，按 `Esc` 返回并保留草稿。导入预览、删除和恢复的确认框默认选中取消，确认时用方向键选中执行项再按 `Enter`；预览较长时用 `PgUp` / `PgDn` 翻页。`Esc` 关闭或取消当前弹窗。

批量导入的管理信息表单显示当前进度。在表单中按 `Esc` 会取消整批导入。按 `R` 刷新时，先核对新旧 API 地址；如果地址尚未显示完整，确认键会先展开后续内容，不会写入。

普通终端的 `use` 原子更新 `~/.kube/config` 软链，拒绝覆盖普通文件。`shell` 和 `run` 内的 `use`、`ns` 只改临时副本，管理命令仍操作真实库。详见[作用域指南](docs/guides/switch-scope.md)。

交互式 `kubenav shell dev -n team-a` 启动后会提示环境和命名空间。输入 `exit` 返回父终端。会话内再次执行 `kubenav shell` 只切换当前副本，不嵌套新进程。

`current` 按 Kubernetes 客户端规则合并 `KUBECONFIG` 多路径，也可查看库外配置。需要实时验证时运行 `kubenav probe`。

## 导入和旧插件迁移

```sh
kubenav import                                  # 选择本地文件、旧文件或 SSH
kubenav import --legacy                         # 批量读取 ~/.kube/config-*
kubenav import --context dev --group team ./config.yaml
kubenav import --all-contexts --tags team,lab ./config.yaml
kubenav import --ssh master-alias --remote-path /etc/kubernetes/admin.conf
kubenav import --refresh ./config.yaml          # 按原来源和 context 刷新
```

在交互式导入向导或 TUI 中选择本地文件后，按 `Tab` 补全路径。多个匹配项先补公共前缀；目录补上 `/` 后可以继续。中文和空格直接输入，无需加引号。SSH 远端路径不补全。

选中 context 后可编辑名称、分组、标签和描述，再确认预览。`--no-edit` 使用预填值和命令行传入的信息，仍会要求确认。完全相同的配置默认跳过；同一来源的数据变化时，用 `--refresh` 保留 ID、路径和管理信息，并清除旧探测结果。同一 API Server 的不同凭据可以共存。

`import --refresh` 和 TUI 的 `R` 会对照 API 地址和命名空间。即使只在本地执行过 `ns`，刷新也可能覆盖该设置。确认前核对目标 ID、来源和全局默认引用；直接使用受管文件的终端会读到新内容，已创建的独立会话副本不变。

导入不会改原文件、默认软链或当前环境。如果 `~/.kube/config` 是普通文件，请按[首次接管与回退](docs/guides/first-adoption.md)备份、导入、移走原文件，再切换并验证。

迁移纯 zsh 插件时，先用 `--legacy` 导入并核对 `kubenav ls`，再切换。原来的 `config-*` 和原默认入口请保留到验收后。如果之前使用的是改名前的 Go 版，则不需要重新导入。

本地证书、密钥和 `tokenFile` 按源文件目录解析后内嵌；SSH 来源的引用在远端读取。源凭据轮换后需要刷新。远端路径默认 `/root/.kube/config`，也接受相对远端家目录的路径。

在前台终端导入或刷新时，直接按 OpenSSH 的提示操作。默认配置下，首次连接会显示主机指纹。通过可信渠道核对后，输入 `yes` 让 OpenSSH 记住主机，或输入 `no` 断开。需要密码时也在 OpenSSH 提示下输入，无需预先安装公钥。主机信任记录遵循你的 SSH 配置，取消后续导入不会撤销已记住的主机。同一次读取复用临时连接，结束后关闭；下次刷新可能需要重新认证。管道和后台任务不提示密码，须能非交互登录。不要把密码写进命令或通过管道传入。

导入只解析配置，不运行 exec 认证程序；后续使用 kubectl 时仍可能运行它，因此只导入可信来源。SSH 来源的相对路径 exec 命令需先改为本机可安装的 PATH 命令或绝对路径。

SQLite 和 YAML 默认存放在 `~/.config/kswitch`，支持 `XDG_CONFIG_HOME` 或 `KUBENAV_HOME`。未设置 `KUBENAV_HOME` 时仍接受旧的 `KSWITCH_HOME`。每个条目使用 `configs/<id>.yaml`，文件模式为 `600`。请在源文件中修改配置后用 `--refresh` 更新。

## 探测和删除

```sh
kubenav probe                          # 当前实际生效配置
kubenav probe --timeout 8s dev
kubenav probe --all
kubenav probe dev -o json              # 完整 ID 或唯一精确名称
kubenav rm dev
```

前台运行 `probe --all` 时，如果 stdout 和 stderr 都是可着色终端，等待期间会显示当前目标和已处理数。失败项也计入进度。按 `Ctrl-C` 中断不会撤销已保存的探测历史。

删除前请核对完整 ID 和引用。预览中的 API 地址省略路径。`rm`、`edit`、`restore` 如果无法完整输出预览，会在确认前停止。恢复终端输出后重新核对预览。

自动化使用 [`probe -o json` 或 `-o yaml`](docs/reference/cli/probe.md#机器协议)。单目标也返回数组。退出 `1` 时查看 stderr：部分目标失败时仍可读取已完成的结果；输出写入失败时请丢弃可能截断的数据。`success` 不代表拥有业务权限。

`ls`、`show`、`current`、`probe` 可单独使用 [`--schema`](docs/reference/cli/help.md#离线-schema) 导出 JSON Schema Draft 2020-12。例如 `kubenav probe --schema` 不访问集群。不要同时指定目标、筛选或 `-o`。

人读模式为每个目标输出一条结果，分开显示服务状态、Kubernetes 版本、身份检查和尝试过的检查接口。例如 `v1:404 → v1beta1:201` 表示新版端点不存在、旧版端点成功返回；`—` 表示没有对应结果。

探测以 **API Server 是否可用** 为准：读取 `/version`，能返回合法版本即为服务可用。受管历史分别保存服务状态和整体结论，不保存身份检查过程。每个目标一份结果：名称、服务状态、Kubernetes 版本、身份检查和检查接口尝试链。交互终端用语义颜色区分状态（可用绿色、失败红/黄）；管道或 `NO_COLOR` 下保持纯文本。

通过 `SelfSubjectReview` 查询 API Server 识别到的身份，参考 [`kubectl auth whoami`](https://github.com/kubernetes/kubectl/blob/v0.31.0/pkg/cmd/auth/whoami.go)，按 `v1`、`v1beta1`、`v1alpha1` 的顺序尝试。仅在端点返回 `404`、`405` 或 `410` 时，才会在同一超时内尝试下一版。三版均返回这些状态码时显示「身份未确认：尝试的检查接口均不受支持」。此时服务可用仍算成功，不能据此推断集群版本或凭据是否有效。

身份检查返回 `401` 或匿名身份表示凭据不可用，整体判定失败；权限不足、响应异常等其他身份结果只作提示。探测不运行 kubeconfig 外部认证程序。

删除前会显示全局默认和本会话 `KUBECONFIG` 中可查到的引用，并要求确认。全局默认必须先切走；其他终端的引用无法枚举。

## 切换命名空间

```sh
kubenav ns                # 列出候选，* 标记当前命名空间
kubenav ns team-a         # 直接切换
```

普通终端的 `ns` 更新当前受管 YAML 和摘要，影响直接使用该文件的所有终端，保留管理信息和探测历史。在 `shell` 或 `run` 中只更新副本；切换条目会重新读取受管文件。

全屏选择时，焦点优先定位到当前命名空间。先核对顶部的「共享条目」或「会话副本」和 context，再按 `Enter` 确认。长名称会在列表下方完整折行显示。按 `?` 查看或关闭键位说明。菜单打开后，如果其他进程切换了目标或修改了配置，确认时会拒绝写入。请重新执行 `kubenav ns` 选择。

候选项优先从集群读取（`GET /api/v1/namespaces`），使用当前 kubeconfig 的凭据和 TLS 设置，不运行外部认证程序。交互选择器会先用本地候选立即显示，服务端列表到达后再替换为服务端结果，等待期间会显示加载提示；按 `Esc` 可取消在途请求并立即退出。能访问 API 时以服务端返回的列表为准，不再混入本地候选。集群不可达、认证失败或使用 exec/auth-provider 认证时，退回本地配置库中出现过的命名空间加 `default`，并提示候选仅来自本地及原因，也可以直接输入任意合法名称。名称按 Kubernetes 规则校验（小写字母、数字和 `-`，最长 63 字符）。

## 备份、恢复和回退

受管 YAML 损坏时，用 `kubenav repair ID --from ./trusted.yaml` 或在 TUI 选中损坏条目按 `F`。使用完整 ID 和含原 context 的可信文件。确认后先保存原件，再替换配置。救援副本含未加密凭据，不是整库归档。见[修复与恢复](docs/guides/backup-restore.md)。

升级前请退出旧版 `shell` 和 `run`。首次打开 v1 或 v2 活动库时，先在 `backups/` 生成并验证迁前 v1 归档，再升级到 v3。旧探测保留服务历史，整体结论为未知。0.5 的普通备份为 v2 归档，旧程序无法读取。如需[回退](docs/guides/backup-restore.md)，请用旧程序将迁前归档恢复到另一个空目录；升级后的变更不在其中。备份不包含会话、临时副本和历史备份。

```sh
kubenav backup ./kubenav-backup.tar.gz
kubenav restore --to "$HOME/.config/kubenav-recovered" ./kubenav-backup.tar.gz
KUBENAV_HOME="$HOME/.config/kubenav-recovered" kubenav ls
```

备份包括同一时点的 SQLite 和凭据 YAML，使用版本号及 SHA-256 校验；不会覆盖同名输出。未压缩的库内容上限为 512 MiB。包的权限为 `600`，内容未加密，离机传输或存放时使用加密渠道或加密存储。恢复先校验并预览，再写入不存在的库路径、私有空目录或已初始化的空库。ID、配置、管理信息和历史探测结果会保留。新机器需另备认证程序、SSH 配置和其他外部依赖，并重新探测。

导入和恢复均不会切换默认环境。回退时重新启用旧插件，恢复此前记下的默认软链目标或普通文件，并还原各终端原有的 `KUBECONFIG`。旧 `config-*` 不会被迁移流程移动或删除。

## 版本与发布

当前版本与变更记录见 [CHANGELOG.md](CHANGELOG.md)。版本判定、发布流程和自动化边界见[版本与发布规范](docs/release.md)：行为变化先记入 `[Unreleased]`，`main` 通过 CI 后推送 `vX.Y.Z` 附注标签，工作流会构建四平台产物并从更新日志生成发布说明。

## 本地验证

```sh
go mod download
make check
make test
```

测试使用临时目录、测试凭据、回环 HTTP/TLS 服务和模拟 SSH。GitHub Actions 在 Ubuntu amd64 上交叉构建并检查 Linux 和 macOS 的 amd64、arm64 四份归档，仅在 Linux amd64 上运行离线测试。

本机验证用 `make verify`，先按[执行指南](tests/README.md)准备历史依赖。安全扫描由 CI 强制执行；本地按需运行 `make tools`、`make tools-check` 和 `make security`。CI 的 `e2e` 作业在 Linux amd64 上分别采集 Go 测试、带历史基线的 tmux 场景和独立 zsh 测试的语句覆盖率。下载 `statement-coverage-linux-amd64` 后打开 `combined.html` 可查看去重后的逐行覆盖情况。

## 智能体技能

`skills/kubenav/` 存放供 AI 编码代理使用的操作说明和评测用例：

- `SKILL.md`：全局、独立会话与单次执行作用域、机器协议、导入备份约束和排障路径。
- `evals/evals.json`：用于回归该说明的评测提示与验收点。
- [TESTING.md](skills/kubenav/TESTING.md)：分层检查、独立评测和基线管理。结论见 [评测记录](skills/kubenav/evals/RESULTS.md)，`skills/kubenav/workspace/` 只保留历史脱敏归档。

这个技能**不会**自动安装到个人环境。按所用代理的约定把它加入技能搜索路径，或直接让代理阅读 `skills/kubenav/SKILL.md`。修改命令、选项、机器协议（`__complete`、`current --prompt`、`current --get-*`）或安全边界时，同步更新该技能，否则代理会按旧行为给建议。

## 开发指南

[仓库开发约定](AGENTS.md) · [文档索引](docs/README.md) · [架构设计](docs/architecture.md) · [编码规则](docs/coding-rules.md) · [规格契约](docs/reference/README.md)

## MVP 历史记录

[需求](.agents/specs/2026-11-26-kswitch/issue.md) · [方案与验收标准](.agents/specs/2026-11-26-kswitch/plan.md) · [执行记录](.agents/specs/2026-11-26-kswitch/task.md)。历史规格保留当时的项目名和验证命令。
