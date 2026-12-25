#!/usr/bin/env python3
"""检查 KubeNav 的包依赖方向。

规则来自 docs/architecture.md 的「包职责与依赖」。只检查生产代码的 import，
不检查测试依赖；结果用于评审，不替代人工判断。
"""

from __future__ import annotations

import subprocess
import sys

MODULE = "github.com/hzhq1255/kubenav"
INTERNAL = MODULE + "/internal/"


def go_list() -> dict[str, list[str]]:
    out = subprocess.run(
        ["go", "list", "-f", '{{.ImportPath}}\t{{join .Imports " "}}', "./..."],
        capture_output=True,
        text=True,
        check=False,
    )
    if out.returncode != 0:
        print(out.stderr.strip() or "go list 失败", file=sys.stderr)
        sys.exit(2)
    packages: dict[str, list[str]] = {}
    for line in out.stdout.splitlines():
        if not line.strip():
            continue
        name, _, imports = line.partition("\t")
        packages[name] = imports.split()
    return packages


def relative(name: str) -> str:
    return name.removeprefix(MODULE + "/")


def forbidden(pkg: str, imports: list[str]) -> list[str]:
    """返回违规的 import 列表。"""
    bad: list[str] = []
    local = relative(pkg)

    def hit(target: str) -> bool:
        return any(imp == target or imp.startswith(target + "/") for imp in imports)

    # 活动库由 library 独占，其他包不能直接打开数据库。
    if local != "internal/library":
        bad += [imp for imp in imports if imp in {"database/sql", "modernc.org/sqlite", "github.com/mattn/go-sqlite3"}]
    if local == "internal/catalog":
        bad += [imp for imp in imports if "." in imp.split("/")[0]]
    if local in {"internal/catalog", "internal/localfs", "internal/kube"}:
        bad += [imp for imp in imports if imp.startswith(INTERNAL)]

    # 命令包之间不互相 import，也不反向依赖终端层。
    if local.startswith("internal/commands/"):
        for imp in imports:
            if imp == MODULE + "/internal/terminal":
                bad.append(imp)
            elif imp.startswith(INTERNAL + "commands/"):
                other = imp.removeprefix(INTERNAL + "commands/").split("/")[0]
                mine = local.removeprefix("internal/commands/").split("/")[0]
                if other != mine:
                    bad.append(imp)

    # 库、受管读取与探测不感知命令层。
    if local in {"internal/library", "internal/managed", "internal/kube", "internal/backup"}:
        for imp in imports:
            if imp.startswith(INTERNAL + "commands/") or imp == MODULE + "/internal/terminal":
                bad.append(imp)

    # 入口只依赖终端根包，三个呈现子包由根包组装，彼此独立。
    terminal = INTERNAL + "terminal"
    allowed_inputs = {
        "internal/terminal/render": set(),
        "internal/terminal/locale": {"kube"},
        "internal/terminal/protocol": {"catalog", "kube", "commands/directory", "commands/activation", "commands/probe"},
    }
    if local.startswith("internal/terminal/"):
        bad += [imp for imp in imports if imp.startswith(INTERNAL)
                and imp.removeprefix(INTERNAL) not in allowed_inputs.get(local, set())]
    elif hit(terminal):
        allowed = {"cmd/kubenav": {"internal/terminal"}, "internal/terminal": set(allowed_inputs)}
        bad += [imp for imp in imports if (imp == terminal or imp.startswith(terminal + "/"))
                and relative(imp) not in allowed.get(local, set())]

    # cmd 只做入口组装。
    if local == "cmd/kubenav":
        for imp in imports:
            if imp.startswith(INTERNAL) and imp != MODULE + "/internal/terminal":
                bad.append(imp)

    return sorted(set(bad))


def main() -> int:
    packages = go_list()
    violations: list[tuple[str, str]] = []
    for pkg, imports in sorted(packages.items()):
        if not pkg.startswith(MODULE + "/"):
            continue
        for imp in forbidden(pkg, imports):
            violations.append((relative(pkg), relative(imp)))

    if violations:
        for pkg, imp in violations:
            print(f"ERROR {pkg} -> {imp}", file=sys.stderr)
        print(f"\n{len(violations)} 处依赖方向违规", file=sys.stderr)
        return 1

    print(f"OK {len(packages)} 个包，依赖方向符合架构约束")
    return 0


if __name__ == "__main__":
    sys.exit(main())
