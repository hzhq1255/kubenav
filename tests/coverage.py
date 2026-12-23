"""合并同一平台、同一源码的 Go set 覆盖率，按语句块去重。"""

import argparse
from collections import defaultdict
import json
import os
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


LIMITS = {"Go": (.85, .80), "E2E": (.75, .70), "Combined": (.90, .85),
          "Storage": (.85, .80), "Changed": (.90, .80)}


def evaluate(metrics, previous=None, strict=False):
    if previous is None:
        print("Combined vs base: N/A (no matching baseline).")
    else:
        delta = (metrics["Combined"] - previous) * 100
        print(f"Combined vs base {previous:.2%}: {delta:+.2f} percentage points.")
        if round(delta, 8) < -0.5:
            print("::warning::Combined coverage dropped by more than 0.5 percentage points.")
    failed = False
    for name, (target, floor) in LIMITS.items():
        if name not in metrics:
            continue
        value = metrics[name]
        block = strict and value < floor
        failed |= block
        level = "::error::" if block else "::warning::" if value < target else ""
        print(f"{level}{name}: {value:.2%}, target {target:.0%}, floor {floor:.0%}")
    return int(failed)


def report(directory, baseline=None, diff=None, strict=False):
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
    toolchain = directory / "toolchain.json"
    conditions = dict(json.loads(toolchain.read_text()), protocol=2) if toolchain.exists() else None
    metrics["conditions"] = conditions
    base = json.loads(baseline.read_text()) if baseline else {}
    previous = base["Combined"] if conditions and base.get("conditions") == conditions else None
    if os.getenv('QUALITY_DETAILS'):
        stats = {k: f'{metrics[k]:.2%}' if k in metrics else 'N/A' for k in LIMITS}
        alerts = [f'{k} 低于目标 {target:.0%}' for k, (target, _) in LIMITS.items() if metrics.get(k, 1) < target]
        delta = (metrics['Combined'] - previous) * 100 if previous is not None else None
        stats['delta_pp'] = 'N/A' if delta is None else round(delta, 3)
        if delta is not None and round(delta, 8) < -0.5:
            alerts.append('综合覆盖率下降超过 0.5 个百分点')
        Path(os.environ['QUALITY_DETAILS']).write_text(json.dumps(dict(metrics=stats, warnings=alerts)))
    (directory / "summary.json").write_text(json.dumps(metrics, indent=2) + "\n")
    return evaluate(metrics, previous, strict)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--diff", type=Path)
    parser.add_argument("--strict", action="store_true", help="低于参考下限时返回非零")
    args = parser.parse_args()
    raise SystemExit(report(args.directory, args.baseline, args.diff, args.strict))
