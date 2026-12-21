"""检查仓库 Skill 的入口、相对引用和评测集；不读取用户安装目录。"""
import json
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
DEV = ROOT / ".agents/skills"
sys.path.insert(0, str(DEV / "skill-eval/scripts"))
from check_suite import check_eval_suite


def inspect(directory):
    directory = directory.resolve()
    errors = []
    entry = directory / "SKILL.md"
    if not entry.is_file():
        return [f"{directory}: 缺少 SKILL.md"]
    parts = entry.read_text().split("---\n", 2)
    if len(parts) != 3 or parts[0] or not parts[2].strip():
        return [f"{entry}: 缺少元数据或正文"]
    if not re.search(rf"^name: {re.escape(directory.name)}$", parts[1], re.M):
        errors.append(f"{entry}: name 与目录不匹配")
    if not re.search(r"^description: (?:[>|]-?\n +)?[^ \n>|].*", parts[1], re.M):
        errors.append(f"{entry}: description 缺失")
    refs = directory / "references"
    pages = [entry, *refs.rglob("*.md")]
    linked = set()
    for page in pages:
        for link in re.findall(r"\[[^\]]*\]\(([^)\s]+)\)", page.read_text()):
            if link.startswith(("https://", "http://", "#")):
                continue
            path = (page.parent / link.split("#")[0]).resolve()
            limit = directory if directory.parent != DEV else ROOT
            if not path.is_relative_to(limit) or not path.exists():
                errors.append(f"{page}: 无效引用 {link}")
            linked.add(path)
    for page in pages[1:]:
        if page.resolve() not in linked:
            errors.append(f"{page}: 未引用")
    if directory.name != "skill-eval" or (directory / "evals").exists():
        errors.extend(check_eval_suite(directory))
        if not errors and json.loads((directory / "evals/evals.json").read_text())["skill_name"] != directory.name:
            errors.append(f"{directory}: skill_name 不匹配")
    return errors


if __name__ == "__main__":
    failed = False
    for root in (DEV, ROOT / "skills"):
        for directory in sorted(root.iterdir()):
            if directory.is_dir():
                errors = inspect(directory)
                print("FAIL" if errors else "OK", directory.name)
                for error in errors:
                    print(error)
                failed |= bool(errors)
    sys.exit(failed)
