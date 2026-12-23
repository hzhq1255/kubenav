"""独立进程、临时库、非 TTY；只比较相同测量条件下的中位数。"""
import json
import math
import os
from pathlib import Path
import platform
import statistics
import subprocess
import tempfile
import time

from e2e_scenarios import fixture


def compare(now, base):
    if not base or base["conditions"] != now["conditions"]:
        print("性能比较 N/A：无同条件基线")
        return {}
    deltas = {}
    for key, sample in now["cases"].items():
        if key not in base["cases"]:
            print(key, "N/A")
            continue
        delta = sample["median_ms"] / base["cases"][key]["median_ms"] - 1
        deltas[key] = delta
        print("::warning::" if delta > .20 else "", key, f"{delta:+.1%}")
    return deltas


def measure(root, run, samples):
    cases = {}

    def sample(name, operation):
        operation(0)
        times = [operation(i) for i in range(1, samples + 1)]
        cases[name] = dict(median_ms=statistics.median(times),
                           p95_ms=sorted(times)[math.ceil(.95 * samples) - 1])
        print(name, cases[name], flush=True)

    external = fixture(root / "outside.yaml", "outside", auth={})
    for n in (1, 10, 100, 1000):
        source = fixture(root / f"set{n}.yaml", *(f"ctx{i}" for i in range(n)), auth={})
        lib = root / f"lib{n}"
        run(lib, "import", "--no-edit", "--all-contexts", source)
        entries = json.loads(run(lib, "ls", "-o", "json")[1])
        if len(entries) != n:
            raise ValueError("测试库大小不符")
        target = entries[0]["id"]
        run(lib, "use", target)
        sample(f"ls/{n}", lambda i: run(lib, "ls")[0])
        sample(f"prompt/{n}", lambda i: run(lib, "current", "--prompt")[0])
        sample(f"external/{n}", lambda i: run(lib, "current", "--prompt", config=external)[0])
        if n in (1, 10):
            sample(f"import/{n}", lambda i: run(root / f"import{n}-{i}", "import",
                                              "--no-edit", "--all-contexts", source)[0])
        if n == 10:
            sample("use/10", lambda i: run(lib, "use", entries[(i+1) % 2]["id"])[0])
            sample("ns/10", lambda i: run(lib, "ns", f"ns-{i}")[0])
        if n in (1, 100):
            sample(f"backup/{n}", lambda i: run(lib, "backup", root / f"{n}-{i}.tgz")[0])
            sample(f"restore/{n}", lambda i: run(lib, "restore", "--to",
                                                root / f"restore{n}-{i}", root / f"{n}-0.tgz")[0])
    return cases


def main():
    output = Path("results/benchmark.json")
    baseline = os.getenv("BENCHMARK_BASELINE")
    base = json.loads(Path(baseline).read_text()) if baseline else None
    samples = int(os.getenv("BENCHMARK_SAMPLES", "21"))
    if samples < 1:
        raise ValueError("BENCHMARK_SAMPLES 必须为正数")
    go = os.getenv("GO", "go")
    conditions = dict(platform=platform.platform(), cpu=platform.processor(),
                      go=subprocess.check_output([go, "version"], text=True).strip(),
                      samples=samples, protocol=1)
    result = dict(conditions=conditions, sha=subprocess.check_output(
        ["git", "rev-parse", "HEAD"], text=True).strip(),
        dirty=bool(subprocess.check_output(["git", "status", "--porcelain"])))
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp).resolve()
        binary = root / "kubenav"
        build = dict(os.environ, CGO_ENABLED="0")
        subprocess.run([go, "build", "-mod=readonly", "-o", binary, "./cmd/kubenav"],
                       env=build, check=True)
        (root / ".kube").mkdir()

        def run(lib, *args, config=None):
            env = dict(HOME=str(root), PATH=os.defpath, XDG_CONFIG_HOME=str(root / ".config"),
                       KUBENAV_HOME=str(lib), NO_COLOR="1", LANG="C.UTF-8")
            if config:
                env["KUBECONFIG"] = str(config)
            start = time.perf_counter()
            p = subprocess.run([binary, *args], input=b"y\n", env=env, cwd=root,
                               capture_output=True, timeout=120)
            if p.returncode:
                raise RuntimeError(f"{args[0]}: exit {p.returncode}, {p.stderr[-220:]!r}")
            return (time.perf_counter() - start) * 1000, p.stdout

        result["cases"] = measure(root, run, samples)
        log = subprocess.check_output([go, "test", "./internal/library", "-run=^$",
                                       "-bench=^BenchmarkLibrary$", "-benchmem"], env=build, text=True)
        print(log)
        result["microbench"] = log.splitlines()
    deltas = compare(result, base)
    if os.getenv('QUALITY_DETAILS'):
        metrics = dict(samples=samples, cases=len(result['cases']),
                       comparison={k: f'{v:+.1%}' for k, v in deltas.items()} or 'N/A')
        warnings = [f'{k} 中位数增加 {v:.1%}' for k, v in deltas.items() if v > .20]
        Path(os.environ['QUALITY_DETAILS']).write_text(json.dumps(dict(metrics=metrics, warnings=warnings)))
    output.parent.mkdir(exist_ok=True)
    output.write_text(json.dumps(result, indent=2) + "\n")


if __name__ == "__main__":
    main()
