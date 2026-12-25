#!/usr/bin/env python3
"""校验 docs/ 的索引完整性和相对链接。

检查项：
1. 源码包与模块入口一一对应，模块、视觉基线和场景手册均可从索引进入；
2. docs/ 内的相对 Markdown 链接可以解析到真实文件；
3. 契约页和手册带有「核对基准」。

只做结构与可解析性检查，不判断内容是否与实现一致。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
DOCS = ROOT / "docs"

LINK_RE = re.compile(r"\[[^\]]*\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)")
SCHEME_RE = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")


def markdown_files(base: Path) -> list[Path]:
    return sorted(p for p in base.rglob("*.md") if p.is_file())


def strip_target(target: str) -> str:
    target = target.split("#", 1)[0]
    return target.split("?", 1)[0].strip()


def check_links(errors: list[str]) -> None:
    for page in markdown_files(DOCS):
        text = page.read_text(encoding="utf-8")
        for raw in LINK_RE.findall(text):
            target = strip_target(raw)
            if not target or SCHEME_RE.match(target) or target.startswith("/"):
                continue
            resolved = (page.parent / target).resolve()
            if not resolved.exists():
                errors.append(f"{page.relative_to(ROOT)}: 链接不存在 -> {raw}")


def source_modules(root: Path) -> dict[Path, Path]:
    # 按源码目录而非当前平台的编译结果枚举，保留其他平台的包。
    packages = {}
    for base in (root / "cmd", root / "internal"):
        for source in base.rglob("*.go"):
            parts = source.relative_to(base).parts
            if source.name.endswith("_test.go") or any(
                p.startswith((".", "_")) or p in {"vendor", "testdata"} for p in parts
            ):
                continue
            key = source.parent.relative_to(root if base.name == "cmd" else base)
            packages[key] = source.parent
    return packages


def check_indexes(errors: list[str]) -> None:
    modules = DOCS / "modules"
    catalog = modules / "README.md"
    packages = source_modules(ROOT)
    required = {DOCS / "README.md": {catalog, DOCS / "development.md", DOCS / "guides/README.md"},
                catalog: set()}
    for key, src in packages.items():
        entry = modules / key / "README.md"
        required[catalog].add(entry)
        required[entry] = {src}

    for page in markdown_files(modules):
        if page == catalog:
            continue
        folder = page.parent
        if folder.name == "visual":
            required.setdefault(folder.parent / "README.md", set()).add(folder / "README.md")
            folder = folder.parent
        if folder.relative_to(modules) not in packages:
            errors.append(f"{page.relative_to(ROOT)}: 无对应源码包")
            continue
        if page.name != "README.md":
            required.setdefault(page.parent / "README.md", set()).add(page)
            if page.parent == folder and page.stem not in {"design", "testing"}:
                required[catalog].add(page)

    guides = DOCS / "guides"
    required[guides / "README.md"] = set(markdown_files(guides)) - {guides / "README.md"}
    for index, targets in required.items():
        if not index.is_file():
            errors.append(f"{index.relative_to(ROOT)}: 缺少索引文件")
            continue
        linked = {(index.parent / strip_target(raw)).resolve()
                  for raw in LINK_RE.findall(index.read_text(encoding="utf-8"))}
        for target in sorted(targets - linked):
            errors.append(f"{target.relative_to(ROOT)}: 未登记在 {index.relative_to(ROOT)}")


def check_baselines(errors: list[str]) -> None:
    for page in markdown_files(DOCS):
        if "核对基准：" not in page.read_text(encoding="utf-8"):
            errors.append(f"{page.relative_to(ROOT)}: 缺少「核对基准」")


def main() -> int:
    if not DOCS.is_dir():
        print(f"缺少文档目录：{DOCS}", file=sys.stderr)
        return 1

    errors: list[str] = []
    check_links(errors)
    check_indexes(errors)
    check_baselines(errors)

    if errors:
        for error in errors:
            print(f"ERROR {error}", file=sys.stderr)
        print(f"\n{len(errors)} 个文档问题", file=sys.stderr)
        return 1

    pages = len(markdown_files(DOCS))
    print(f"OK {pages} 个文档：链接可解析、索引完整、核对基准齐全")
    return 0


if __name__ == "__main__":
    sys.exit(main())
