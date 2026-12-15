---
name: skill-eval
description: >-
  为 Skill 建立版本化评测集、执行发版前行为评测、冻结基线、比较版本或判定运行是否有效时使用。
  用户提到评测、eval、benchmark、数据集、检查规则、冻结基线、版本对比、发版测试、
  “跑一下这个 skill”或“这次能不能冻结”时使用，即使未点名 skill-eval。
  只记录实际执行与可定位证据，不把模拟、单次对照或模型自述冒充生产验证。
metadata:
  version: "0.1.1"
---

# Skill 评测

评测前先固定条件：数据集、检查规则、执行模型、裁判和重复次数。条件未定就开跑，结果只能当探索，不能当基线。

## 先读

- [数据与运行契约](references/contract.md)：`evals.json`、`checks.json`、运行目录、`manifest.json`、冻结与比较规则。
- 仓库测试策略见 [KubeNav 评测流程](../../../skills/kubenav/TESTING.md)；本 Skill 负责 L3 行为评测和基线管理。

## 使用前核对

1. `git status --short --branch`，确认被测 Skill 版本、是否有未提交改动。
2. 确认数据集版本与场景 ID；新增场景用稳定短名，不复用已删除的 ID。
3. 确认实际模型身份 `provider/model#variant`（例如 `zai-coding-plan/glm-5.3-flash#low`）；不写宿主默认值，不隐式换模型。
4. 正式评测不读生产凭据、不写生产系统、不改全局配置。

## 执行

执行者与裁判必须是独立上下文：

- 执行者只拿 Skill、公开夹具和用户请求，不拿断言、期望答案、评分规则或历史结果。
- 裁判只拿当次输出、任务和评分依据，不拿基线分数或过往评价。
- 候选与基线同一 prompt、同一夹具、各自独立目录，执行者不跨组读取。

重大变更（流程、模板、触发规则、写入门禁、共享接口）每场景至少 3 次；普通对照 1 次并注明局限。运行产物按契约放到 `workspace/<skill>/runs/<YYYYMMDD>-<短名>/`，目录唯一，不复用或覆盖。

## 判定

- 确定性检查先行（`checks.json`），语义评分其次（`assertions`）。关键项只能二值。
- 默认通过条件：关键项全过且确定性检查全过。项目定义百分制时，先固定维度权重与阈值。
- 基础设施错误使整轮无效；格式失败保留并单列可解析率，不伪装成业务失败或通过。
- 每项判定给 `{text, passed, evidence}`，证据能定位到实际输出或文件，模型自述不算证据。

## 冻结与比较

- **首次完整有效运行即冻结**为基线，即使不通过；之后的新结果另存，不挑选最好一次。
- 冻结目录记录树哈希，拒绝覆盖；先 `verify` 再使用。
- 比较要求数据集、模型/变体、裁判提示词、重复次数和配置一致；只有被测 Skill 内容可以变化。条件不同标为不可比，不把换条件带来的差异算作优化收益。

## 命令

```bash
python3 .agents/skills/skill-eval/scripts/check_suite.py <skill 目录或运行目录>
python3 -m unittest discover -s .agents/skills/skill-eval/tests -v
```

执行与评分复用宿主子代理和 skill-creator 的对照跑法；汇总与审阅用 skill-creator 的 `aggregate_benchmark`、`eval-viewer/generate_review.py`。本 Skill 不内置模型调用。

## 交付

- 说明版本、运行有效性、各场景结果、关键失败、模型身份来源、条件与证据缺口。
- 设计评测集时，同时写明执行者与裁判各自拿到什么：执行者不拿断言、期望答案或评分规则。
- 结论写回 `<skill>/evals/RESULTS.md`（入库）；运行产物留在 `workspace/`（Git 忽略）。
- 没有实际执行或无法验证的部分写「未验证」，不补造通过。
