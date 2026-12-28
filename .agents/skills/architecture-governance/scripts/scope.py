"""统计版本改动和包规模。0 无新增触发项，2 需要治理，1 无法评估。"""

import os
import subprocess
import sys
from pathlib import Path, PurePosixPath


PACKAGE_LINES = 2000
PACKAGE_FILES = 15
FILE_LINES = 500


def git(*args):
    return subprocess.check_output(["git", *args])


def production_go(path):
    return (path.parts[0] in {"cmd", "internal"} and path.suffix == ".go"
            and not path.name.endswith("_test.go")
            and not any(part.startswith((".", "_")) or part in {"vendor", "testdata"}
                        for part in path.parts))


def measure(diff):
    packages = set()
    files = lines = 0
    for record in diff.split(b"\0"):
        if not record:
            continue
        added, removed, raw = record.split(b"\t", 2)
        path = PurePosixPath(os.fsdecode(raw))
        if production_go(path):
            packages.add(str(path.parent))
        elif str(path) != "kubenav.plugin.zsh":
            continue
        files += 1
        lines += int(added) + int(removed)
    return packages, files, lines


def sizes(ref=None, packages=None):
    """读取受影响包的全部生产文件；本地诊断同时包含未跟踪源码。"""
    if ref:
        names = git("ls-tree", "-r", "-z", "--name-only", ref, "--", "cmd", "internal")
    else:
        names = git("ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "cmd", "internal")
    result = {}
    for raw in names.split(b"\0"):
        path = Path(os.fsdecode(raw))
        if not raw or not production_go(path):
            continue
        package = str(path.parent)
        if packages is not None and package not in packages:
            continue
        if ref:
            data = git("cat-file", "blob", f"{ref}:{path}")
        else:
            if path.is_symlink():
                raise ValueError(f"源码为符号链接：{path}")
            try:
                data = path.read_bytes()
            except FileNotFoundError:
                continue  # 已在工作区删除
        result.setdefault(package, {})[path.name] = len(data.splitlines())
    return result


def size_hits(snapshot):
    hits = {}
    for package, files in snapshot.items():
        if len(files) >= PACKAGE_FILES:
            hits[f"{package} 生产文件"] = len(files)
        total = sum(files.values())
        if total >= PACKAGE_LINES:
            hits[f"{package} 总行数"] = total
        for name, lines in files.items():
            if lines >= FILE_LINES:
                hits[f"{package}/{name} 行数"] = lines
    return hits


def review_sizes(before, after):
    previous = size_hits(before)
    reasons = []
    for key, value in sorted(size_hits(after).items()):
        if key in previous:
            print(f"存量复核：{key} {previous[key]} → {value}")
        else:
            reasons.append(f"{key} {value}")
    return reasons


def triggers(packages, files, lines):
    return [label for label, hit in (
        ("生产包 ≥ 5", len(packages) >= 5),
        ("生产文件 ≥ 15", files >= 15),
        ("增删行 ≥ 1000", lines >= 1000),
    ) if hit]


def main(args):
    try:
        if args == ["--worktree"]:
            hits = size_hits(sizes())
            print("工作区职责复审（仅本地诊断，不用于发布放行）")
            for key, value in sorted(hits.items()):
                print(f"{key} {value}")
            return 2 if hits else 0
        if len(args) != 4 or args[0] != "--from" or args[2] != "--head":
            sys.exit("用法：scope.py --from 上一正式标签 --head 候选提交，或 scope.py --worktree")
        base, head = [git("rev-parse", "--verify", "--end-of-options", ref + "^{commit}").decode().strip()
                      for ref in (args[1], args[3])]
        if base == head:
            sys.exit("基线与候选相同，无法评估")
        git("merge-base", "--is-ancestor", base, head)
        stats = measure(git("diff", "--no-renames", "--numstat", "-z", base, head, "--"))
        before, after = sizes(base, stats[0]), sizes(head, stats[0])
    except (OSError, subprocess.CalledProcessError, ValueError) as exc:
        sys.exit(f"无法评估，请核对版本、祖先关系及生产文件统计：{exc}")
    packages, files, lines = stats
    print(f"{args[1]} ({base}) → {head}")
    print(f"生产包 {len(packages)}，生产文件 {files}，增删行 {lines}")
    print("涉及包：" + (", ".join(sorted(packages)) or "无"))
    reasons = triggers(*stats) + review_sizes(before, after)
    if reasons:
        print("进入治理：" + "；".join(reasons))
        return 2
    print("未新增规模触发项，仍须核对存量、职责和安全边界。")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
