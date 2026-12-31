#!/usr/bin/env python3
"""生成上一个发布标签到 HEAD 的知识库同步报告。

门禁规则见 docs/release.md#知识库同步门禁。脚本只负责收集证据，不判断
语义是否正确，也不因为缺少 docs diff 就判定失败：内部重构不需要契约页。
"""

from __future__ import annotations

import argparse
import subprocess
import sys


def git(*args: str) -> str:
    return subprocess.run(
        ["git", *args], check=True, capture_output=True, text=True
    ).stdout


def previous_tag() -> str:
    return git("describe", "--tags", "--abbrev=0").strip()


def classify(path: str) -> str:
    if path.startswith("docs/"):
        return "docs"
    if path.startswith("skills/kubenav/"):
        return "skill"
    if path.startswith(".agents/skills/"):
        return "maintenance-skill"
    if path == "kubenav.plugin.zsh" or path.startswith(("internal/commands/", "internal/cli/", "internal/tui/", "internal/terminal/")):
        return "terminal"
    if path.startswith(("internal/", "cmd/")):
        return "code"
    if path.startswith("tests/"):
        return "tests"
    return "other"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--from", dest="base", help="起始引用，默认取上一个发布标签"
    )
    parser.add_argument(
        "--head", default="HEAD", help="结束引用，默认 HEAD"
    )
    args = parser.parse_args()

    try:
        base = args.base or previous_tag()
        output = git("diff", "--no-renames", "--name-status", f"{base}..{args.head}")
    except subprocess.CalledProcessError as err:
        print(err.stderr.strip() or "git 命令失败", file=sys.stderr)
        return 1

    entries = [line.split("\t", 1) for line in output.splitlines() if line.strip()]
    if not entries:
        print(f"{base}..{args.head} 没有文件变化。")
        return 0

    groups: dict[str, list[tuple[str, str]]] = {}
    for status, path in entries:
        groups.setdefault(classify(path), []).append((status, path))

    print(f"知识库同步范围：{base}..{args.head}")
    print()
    for name in ("terminal", "code", "docs", "skill", "maintenance-skill", "tests", "other"):
        items = groups.get(name)
        if not items:
            continue
        print(f"[{name}] {len(items)} 个文件")
        for status, path in items:
            print(f"  {status}\t{path}")
        print()

    print("复核提示：")
    if "terminal" in groups:
        print("  - 终端或插件变更：核对 docs/reference/cli/*、docs/guides/* 与 docs/design.md。")
    if "code" in groups:
        print("  - 命令/模块变更：核对 docs/architecture.md 与 docs/reference/modules/*。")
    if "docs" not in groups:
        print("  - 没有 docs/ diff；若确为内部重构，请在交付说明写明「无需更新契约」。")
    if "skill" not in groups:
        print("  - 没有 skills/kubenav/ diff；请核对是否漏改或记录无需修改的依据。")
    if "maintenance-skill" not in groups:
        print("  - 没有 .agents/skills/ diff；请核对维护流程、脚本和模板是否需要同步。")
    print("  - 按 docs/release.md 的 Skill 同步门禁分别记录两类影响和适用验证；文件变化不能证明语义一致。")
    print("  - 运行：python3 .agents/skills/docs-maintenance/scripts/check_docs.py")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
