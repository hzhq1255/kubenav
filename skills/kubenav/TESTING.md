# KubeNav Skill 评测

本仓库的 `skills/kubenav/` 与 CLI 一起验证。流程移植自中央 skills 仓库 `68c10c1` 的 `TESTING.md` 和 `skill-eval`，不要求本机存在该仓库。同步时按场景 ID 核对差异；不要用旧副本覆盖当前命令说明。

## L1 静态检查与 L2 确定性测试

从仓库根运行：

```sh
git diff --check
python3 -B tests/check_skills.py
python3 -B -m unittest discover -s .agents/skills/skill-eval/tests -v
```

核对 `SKILL.md` 的名称、描述和引用文件。校验器只检查数据集、可选规则或运行清单的结构；单测验证校验器。CLI 行为另用[离线验收](../../tests/README.md)验证，不把这两层当作模型得分。

### 独立安装与一致性检查

在仓库根运行下列命令，把用户 Skill 复制到新的独立目录。`dest` 可替换为宿主认可且尚不存在的安装路径。先确认位置和授权，已存在时先对比，不直接覆盖。不要安装 `evals/`、`workspace/` 或开发技能。

```sh
dest=$(mktemp -d)/kubenav
mkdir "$dest" && cp -R skills/kubenav/SKILL.md skills/kubenav/references "$dest/"
cmp skills/kubenav/SKILL.md "$dest/SKILL.md"
diff -ru skills/kubenav/references "$dest/references"
```

更新时对旧安装路径执行同样的 `cmp`、`diff`，先保留旧副本，再按授权切换到验证过的新目录。两项都相同仅证明文件一致；触发和实际使用另按 L4 验收。

## L3 行为回归

数据集 `2.4.0` 保留 `2.3.0` 的八个场景，新增 `probe-interrupted-progress`：区分已处理数、成功数与已保存的历史，核对中断后的验证方法。旧版评分不可直接比较。`probe-status-identity` 要求身份检查返回 HTTP 401 或识别为 `system:anonymous` 均使整体探测失败。`ssh-password-handoff` 仍单独检查密码交接、主机信任和写入确认。

1. 固定 [数据集](evals/evals.json)、被测正文和引用文件的快照、Git 版本与未提交差异、实际执行及裁判模型和变体、评分规则、重复次数。`2.0.0` 保留五个场景 ID，按 0.4 更新隔离、优先级及继承判据，不能沿用 1.1.0 评分。各项二值判定，错误建议修改共享配置、误判凭据或误用历史状态均不能由其他题抵消。
2. 在仓库根 `workspace/kubenav/runs/<日期>-<唯一名称>/` 按[运行契约](../../.agents/skills/skill-eval/references/contract.md)建目录。每题、每组使用独立上下文，输入只有对应版本的技能、公开夹具和请求。需要运行二进制时用临时 HOME、合成库和模拟依赖；禁止读取真实配置或向执行者提供答案、断言和历史结果。
3. 先验输出结构，再由独立裁判逐条对照 `assertions`，记录 `text`、`passed` 和可定位的 `evidence`。普通单轮只作回归，不报提升；流程、权限等重大变更每场景至少三次。由宿主执行模型调用，审阅可用 skill-creator 的 `aggregate_benchmark` 和 `generate_review.py`。
4. 运行 `python3 .agents/skills/skill-eval/scripts/check_suite.py <运行目录>` 检查清单。另核验结果、模型身份和证据。首次完整有效运行即使失败也冻结到 `workspace/kubenav/baselines/`，记录并复核树哈希，不覆盖。缺少模型身份、隔离或关键证据的运行只记未证，不冻结。结构校验器不执行评分、冻结或比较。
5. 仅将脱敏结论写入 [RESULTS.md](evals/RESULTS.md)。旧 `workspace/iteration-*` 使用不同条件，不能作为新数据集的可比基线。

## L4 分发冒烟

仅在分发 Skill 时，把 `SKILL.md` 和引用资源复制到独立安装目录，排除评测和历史产物。用新会话分别验证显式点名、未点名但需要接手、相似但不应接手三类新请求；区分未发现、接手错误与未验证。无需修改全局安装。
