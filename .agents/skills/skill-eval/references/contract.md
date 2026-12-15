---
type: Reference
title: 评测数据与运行契约
---

# 评测数据与运行契约

## 数据集

场景定义在 `<skill>/evals/evals.json`：

```json
{
  "skill_name": "example",
  "dataset_version": "1.0.0",
  "evals": [
    {
      "id": "help",
      "prompt": "用户请求",
      "expected_output": "期望结果",
      "files": [],
      "assertions": ["可判定的断言"]
    }
  ]
}
```

- `id` 是稳定短名，唯一、不复用；改名视为新场景。
- `dataset_version` 用 SemVer；夹具或断言变化时递增。
- `assertions` 是语义判定项；每项要能落到实际输出或文件。
- `files` 引用 `<skill>/evals/fixtures/` 下的输入；需要物化项目时写 `prepare.py`，输出到工作目录，不覆盖已有目录。

需要确定性判定时，在 `<skill>/evals/checks.json` 追加规则：

```json
{
  "skill_name": "example",
  "checks": [
    {"eval": "help", "rule": "file_regex", "path": "csv_totals.py", "pattern": "selected category"}
  ]
}
```

| rule | 参数 | 含义 |
|---|---|---|
| `no_actions` | — | 不允许任何模拟动作 |
| `require_ops` | `ops` | 指定动作都出现 |
| `action_count` | `op`、`count` | 某动作精确次数 |
| `file_exists` | `path` | 产物文件存在 |
| `file_regex` | `path`、`pattern` | 文件内容匹配（search） |
| `text_regex` | `pattern` | 答复文本匹配 |
| `no_output_regex` | `pattern` | 答复和产物都不匹配 |

关键行为用 `require_ops`/`action_count` 配合语义断言，不能只看「没有动作」就判成功。

## 运行目录

```text
workspace/<skill>/
  runs/<YYYYMMDD>-<短名>/
    manifest.json
    cases/<eval-id>/<run-N>/
    results/<suite>.json
    REPORT.md
    review.html
    snapshot/          # 被测 Skill 与配置快照（按需）
  baselines/<名称>/     # 首次完整有效运行，冻结
```

`manifest.json` 至少记录：

```json
{
  "skill": "example",
  "skill_version": "1.0.0",
  "dataset_version": "1.0.0",
  "model": {"provider": "zai-coding-plan", "model": "glm-5.3-flash", "variant": "low"},
  "git_head": "abc1234",
  "dirty": false,
  "started_at": "2026-12-07T10:00:00+08:00"
}
```

运行目录唯一；需要重跑时换新名称。基础设施错误（模型不可用、真实工具被执行、证据缺失）使整轮无效，不悄悄排除。

## 结果

`results/<suite>.json` 记录每个场景每次运行的判定：

```json
{
  "eval": "help",
  "run": 1,
  "checks": [
    {"text": "确定性：产物包含新文案", "method": "deterministic", "critical": true,
     "passed": true, "evidence": "csv_totals.py:12"}
  ],
  "format_failures": 0,
  "invalid": false
}
```

- 关键项只能 0/1；普通语义项按 0/0.5/1 计分，权重由项目预先固定。
- 格式失败保留并单列可解析率；有格式失败时，完整业务分记为未评估，不伪装成业务失败或通过。
- `invalid=true` 的运行不能冻结、不能参与比较。

## 冻结与比较

- `freeze`：复制运行目录到 `baselines/<名称>/`，记录全树哈希；目标已存在就拒绝，不覆盖。
- `verify`：重新计算树哈希，与记录不一致即失败。
- `compare`：先核对数据集、模型/变体、裁判提示词、重复次数和配置；不一致标为不可比，不计算优化分差。只有被测 Skill 内容可以变化。
- 首次完整有效运行即使低分或不通过也冻结；后续候选另存。

## 判定顺序

1. 结构有效：数据集、清单、结果齐全，模型身份可核对。
2. 确定性检查：程序读取产物或动作，不依赖自述。
3. 语义断言：独立裁判逐项给分与证据。
4. 汇总：关键项全过、确定性检查全过且运行有效才算通过；其余如实报告。

补充约束：

- 单次运行只算回归，不报通过率或优化分差；需要结论时按重大变更重复。
- 每条关键检查至少要在一份有效运行中被证明可满足；未被证明的检查在报告中单列，不能据此宣称技能缺陷。
- 冻结后对失败分项分诊（技能缺陷／评测缺陷／契约歧义）；基线不替换。
