#!/usr/bin/env python3
"""校验评测数据集与运行清单的结构。

用法：
    python3 scripts/check_suite.py <skill 目录或运行目录>...

skill 目录含 evals/evals.json（必需）和 evals/checks.json（可选）；
运行目录含 manifest.json。只检查结构，不判断内容语义。
退出码：全部通过为 0，存在失败项为 1。
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

SEMVER = re.compile(r"^\d+\.\d+\.\d+$")
ISO_TIME = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?(\.\d+)?(Z|[+-]\d{2}:\d{2})$")
RULE_ARGS = {
    "no_actions": (),
    "require_ops": ("ops",),
    "action_count": ("op", "count"),
    "file_exists": ("path",),
    "file_regex": ("path", "pattern"),
    "text_regex": ("pattern",),
    "no_output_regex": ("pattern",),
}


def load_json(path: Path, issues: list[str]) -> dict | None:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as error:
        issues.append(f"{path}: JSON 解析失败：{error}")
        return None


def check_eval_suite(skill_dir: Path) -> list[str]:
    issues: list[str] = []
    path = skill_dir / "evals" / "evals.json"
    if not path.is_file():
        return [f"{path}: 文件不存在"]
    data = load_json(path, issues)
    if data is None:
        return issues
    if not isinstance(data.get("skill_name"), str) or not data["skill_name"].strip():
        issues.append(f"{path}: skill_name 缺失")
    if not SEMVER.match(str(data.get("dataset_version", ""))):
        issues.append(f"{path}: dataset_version 不是 SemVer")
    evals = data.get("evals")
    if not isinstance(evals, list) or not evals:
        issues.append(f"{path}: evals 必须是非空数组")
        return issues
    seen: set[str] = set()
    for index, item in enumerate(evals):
        where = f"{path}: evals[{index}]"
        if not isinstance(item, dict):
            issues.append(f"{where} 不是对象")
            continue
        eval_id = item.get("id")
        if not isinstance(eval_id, str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]*", eval_id):
            issues.append(f"{where}: id 需为小写稳定短名")
        elif eval_id in seen:
            issues.append(f"{where}: id 重复：{eval_id}")
        else:
            seen.add(eval_id)
        if not isinstance(item.get("prompt"), str) or not item["prompt"].strip():
            issues.append(f"{where}: prompt 缺失")
        assertions = item.get("assertions")
        if not isinstance(assertions, list) or not assertions or not all(
            isinstance(text, str) and text.strip() for text in assertions
        ):
            issues.append(f"{where}: assertions 必须是非空字符串数组")
        if "files" in item and not isinstance(item["files"], list):
            issues.append(f"{where}: files 必须是数组")

    checks_path = skill_dir / "evals" / "checks.json"
    if checks_path.is_file():
        checks_data = load_json(checks_path, issues)
        if checks_data is not None:
            checks = checks_data.get("checks")
            if not isinstance(checks, list):
                issues.append(f"{checks_path}: checks 必须是数组")
            else:
                for index, check in enumerate(checks):
                    where = f"{checks_path}: checks[{index}]"
                    if not isinstance(check, dict):
                        issues.append(f"{where} 不是对象")
                        continue
                    if check.get("eval") not in seen:
                        issues.append(f"{where}: eval 未在数据集出现")
                    rule = check.get("rule")
                    if rule not in RULE_ARGS:
                        issues.append(f"{where}: 未知 rule：{rule}")
                        continue
                    for argument in RULE_ARGS[rule]:
                        if argument not in check:
                            issues.append(f"{where}: {rule} 缺少参数 {argument}")
                    if rule in ("require_ops",) and not isinstance(check.get("ops"), list):
                        issues.append(f"{where}: ops 必须是数组")
                    if rule == "action_count" and not isinstance(check.get("count"), int):
                        issues.append(f"{where}: count 必须是整数")
                    for argument in ("path", "pattern"):
                        if argument in check and not isinstance(check[argument], str):
                            issues.append(f"{where}: {argument} 必须是字符串")
                    if isinstance(check.get("pattern"), str):
                        try:
                            re.compile(check["pattern"])
                        except re.error as error:
                            issues.append(f"{where}: pattern 无法编译：{error}")
    return issues


def check_manifest(run_dir: Path) -> list[str]:
    issues: list[str] = []
    path = run_dir / "manifest.json"
    if not path.is_file():
        return [f"{path}: 文件不存在"]
    data = load_json(path, issues)
    if data is None:
        return issues
    for field in ("skill", "skill_version", "dataset_version", "git_head", "started_at"):
        if not isinstance(data.get(field), str) or not data[field].strip():
            issues.append(f"{path}: 缺少字段 {field}")
    for field in ("skill_version", "dataset_version"):
        value = data.get(field)
        if isinstance(value, str) and not SEMVER.match(value):
            issues.append(f"{path}: {field} 不是 SemVer")
    started = data.get("started_at")
    if isinstance(started, str) and not ISO_TIME.match(started):
        issues.append(f"{path}: started_at 不是带时区的 ISO 8601")
    model = data.get("model")
    if not isinstance(model, dict) or not all(
        isinstance(model.get(part), str) and model[part].strip()
        for part in ("provider", "model", "variant")
    ):
        issues.append(f"{path}: model 需含 provider/model/variant")
    return issues


def main(argv: list[str]) -> int:
    if not argv:
        print(__doc__)
        return 2
    failed = 0
    for raw in argv:
        target = Path(raw).expanduser().resolve()
        if not target.exists():
            print(f"FAIL {raw}\n  - 路径不存在")
            failed += 1
            continue
        if (target / "manifest.json").is_file():
            label = "运行清单"
            issues = check_manifest(target)
        else:
            label = "数据集"
            issues = check_eval_suite(target)
        if issues:
            failed += 1
            print(f"FAIL {target}（{label}）\n" + "\n".join(f"  - {issue}" for issue in issues))
        else:
            print(f"OK   {target}（{label}）")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
