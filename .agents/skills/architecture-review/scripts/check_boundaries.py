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

    # 活动库由 storage 独占，其他包不能直接打开数据库。
    if local != "internal/storage":
        bad += [imp for imp in imports if imp in {"database/sql", "modernc.org/sqlite", "github.com/mattn/go-sqlite3"}]
    model = INTERNAL + "environment/model"
    if local == "internal/environment/model":
        bad += [imp for imp in imports if "." in imp.split("/")[0]]
    if local in {"internal/common/localfs", "internal/common/render", "internal/kube"}:
        bad += [imp for imp in imports if imp.startswith(INTERNAL)]
    if local == "internal/common/locale":
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp != INTERNAL + "kube"]
    if local == "internal/settings":
        allowed = ("common/locale", "common/localfs", "storage")
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp.removeprefix(INTERNAL) not in allowed]
    if local != "internal/terminal" and hit(INTERNAL + "settings"):
        bad.append(INTERNAL + "settings")
    if local == "internal/wiring":
        allowed = ("activation", "backup", "environment", "environment/model", "importing", "probe", "storage")
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp.removeprefix(INTERNAL) not in allowed]
    if local != "internal/terminal" and hit(INTERNAL + "wiring"):
        bad.append(INTERNAL + "wiring")
    if local == "internal/terminal" and hit(INTERNAL + "storage"):
        bad.append(INTERNAL + "storage")
    if local == "internal/storage":
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp != model]

    # 命令包之间不互相 import，也不反向依赖终端层。
    if local == "internal/commands" or local.startswith("internal/commands/"):
        if hit(INTERNAL + "storage"):
            bad.append(INTERNAL + "storage")
        if local != "internal/commands/tui" and hit(INTERNAL + "tui"):
            bad.append(INTERNAL + "tui")
    if local.startswith("internal/commands/"):
        for imp in imports:
            if imp == INTERNAL + "commands":
                bad.append(imp)
            elif imp.startswith(INTERNAL + "commands/"):
                other = imp.removeprefix(INTERNAL + "commands/").split("/")[0]
                mine = local.removeprefix("internal/commands/").split("/")[0]
                if other != mine:
                    bad.append(imp)

    # 各用例可以复用环境能力。跨用例协作通过调用方接口组装。
    domains = ("activation", "importing", "probe", "backup")
    name = local.removeprefix("internal/").split("/")[0]
    if local == "internal/cli/process":
        allowed = ("activation", "cli/view", "common/locale", "interaction", "presentation")
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp.removeprefix(INTERNAL) not in allowed]
    elif local in ("internal/cli/view", "internal/cli/selector", "internal/cli/console"):
        allowed = ("interaction", "presentation", "common/locale", "common/render")
        if local == "internal/cli/selector":
            allowed += ("environment", "activation", "kube", "cli/view", "cli/console")
        if local == "internal/cli/console":
            allowed += ("cli/view", "environment/model")
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and imp.removeprefix(INTERNAL) not in allowed]
    elif name in ("presentation", "protocol", "cli"):
        allowed = {
            "cli": ("cli", "protocol"),
            "presentation": ("presentation", "common/locale", "common/render", "common/localfs"),
            "protocol": ("protocol", "activation", "environment", "probe", "kube"),
        }[name]
        bad += [imp for imp in imports if imp.startswith(INTERNAL) and not any(
            imp == INTERNAL + target or imp.startswith(INTERNAL + target + "/") for target in allowed
        )]
        if name == "protocol":
            bad += [imp for imp in imports if imp in ("github.com/spf13/cobra", "github.com/spf13/pflag")]
    if name == "tui":
        bad += [INTERNAL + target for target in ("cli", "commands", "storage", "protocol") if hit(INTERNAL + target)]
        bad += [imp for imp in imports if imp == "github.com/spf13/cobra"]
    if name == "interaction":
        bad += [INTERNAL + target for target in ("cli", "commands", "tui", "storage", "protocol") if hit(INTERNAL + target)]
        bad += [imp for imp in imports if not imp.startswith(INTERNAL) and "." in imp.split("/")[0]]
    if name in (*domains, "environment"):
        bad += [INTERNAL + other for other in domains if other != name and hit(INTERNAL + other)]
    if name in (*domains, "environment", "storage", "kube"):
        ui = ("presentation", "interaction", "protocol", "tui", "cli", "commands", "common/locale", "common/render")
        bad += [INTERNAL + target for target in ui if hit(INTERNAL + target)]

    # 只有 cmd 可以依赖 terminal。
    if local != "cmd/kubenav" and hit(MODULE + "/internal/terminal"):
        bad.append(MODULE + "/internal/terminal")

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
