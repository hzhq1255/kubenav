"""合并同一平台、同一源码的 Go set 覆盖率，按语句块去重。"""

import argparse
from collections import defaultdict
import json
from pathlib import Path
import re


MODULE = "github.com/hzhq1255/kubenav/"


def changed_ranges(diff):
    """只取 git diff -U0 的新文件行区间，删除行不参与统计。"""
    ranges = defaultdict(list)
    current = None
    for line in diff.splitlines():
        if line.startswith("diff --git "):
            current = None
        elif current is None and line.startswith("+++ b/"):
            current = line[6:]
        elif current and line.startswith("@@ "):
            match = re.match(r"@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@", line)
            if not match:
                raise ValueError("Invalid diff hunk")
            start, count = int(match[1]), int(match[2] or 1)
            if count:
                ranges[current].append((start, start + count - 1))
    return ranges


def touches_change(location, ranges):
    path, span = location.rsplit(":", 1)
    start, end = (int(pos.split(".")[0]) for pos in span.split(","))
    return any(start <= last and end >= first for first, last in ranges.get(path, ()))


def read_profile(path):
    blocks = {}
    with path.open() as stream:
        if stream.readline().strip() != "mode: set":
            raise ValueError(f"{path}: expected set coverage")
        for line in stream:
            location, size, hit = line.split()
            key = (location, int(size))
            blocks[key] = blocks.get(key, False) or int(hit) > 0
    if not any(blocks.values()):
        raise ValueError(f"{path}: no executed statements")
    return blocks


def report(directory, baseline=None, diff=None):
    ranges = changed_ranges(diff.read_text()) if diff else {}
    unit, e2e, shell = [read_profile(directory / name) for name in
                        ("unit.out", "e2e.out", "zsh.out")]
    if not unit.keys() == e2e.keys() == shell.keys():
        raise ValueError("Coverage profiles have different source blocks")
    totals = {}
    with (directory / "combined.out").open("w") as output:
        print("mode: set", file=output)
        for key in sorted(unit):
            location, size = key
            combined = unit[key] or e2e[key] or shell[key]
            print(location, size, int(combined), file=output)
            relative = location.removeprefix(MODULE)
            groups = ["Total", relative.rsplit("/", 1)[0]]
            if touches_change(relative, ranges):
                groups.append("Changed blocks")
            for group in groups:
                counts = totals.setdefault(group, [0] * 5)
                for i, hit in enumerate((True, unit[key], e2e[key], unit[key] or e2e[key], combined)):
                    counts[i] += size * hit
    print("### Go statement coverage")
    print("| Package | Statements | Go tests | E2E | Go + E2E | Including zsh |")
    print("|---|---:|---:|---:|---:|---:|")
    for group, (size, *counts) in totals.items():
        if not size:
            continue
        print(f"| {group} | {size} | " + " | ".join(f"{n/size:.1%}" for n in counts) + " |")
    size, go, tmux, _, combined = totals["Total"]
    library = totals["internal/library"]
    metrics = {"Go": go / size, "E2E": tmux / size, "Combined": combined / size,
               "Storage": library[-1] / library[0]}
    print()
    changed = totals.get("Changed blocks")
    if changed and changed[0]:
        metrics["Changed"] = changed[-1] / changed[0]
    else:
        print("Changed blocks: N/A (no diff or no changed executable blocks).")
    (directory / "summary.json").write_text(json.dumps(metrics, indent=2) + "\n")
    if baseline:
        previous = json.loads(baseline.read_text())["Combined"]
        delta = (metrics["Combined"] - previous) * 100
        print(f"Combined vs base {previous:.2%}: {delta:+.2f} percentage points.")
        if round(delta, 8) < -0.5:
            print("::warning::Combined coverage dropped by more than 0.5 percentage points.")
    else:
        print("Combined vs base: N/A (no matching baseline).")
    for name, target in {"Go": .85, "E2E": .75, "Combined": .90, "Storage": .85, "Changed": .90}.items():
        if name in metrics and metrics[name] < target:
            print(f"::warning::{name} coverage {metrics[name]:.2%} below target {target:.0%}.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--diff", type=Path)
    args = parser.parse_args()
    report(args.directory, args.baseline, args.diff)
