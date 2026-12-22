"""本地和 CI 共用检查入口。返回非零时，后续必检项明确标为未执行。"""
import os
import subprocess
import sys


GO = os.getenv("GO", "go")
SKILLS = ".agents/skills/"
CHECKS = {
    "format": ["gofmt", "-l", "cmd", "internal"],
    "vet": [GO, "vet", "-mod=readonly", "./..."],
    "zsh": ["zsh", "-n", "kubenav.plugin.zsh"],
    "architecture": [sys.executable, "-B", SKILLS + "architecture-review/scripts/check_boundaries.py"],
    "docs": [sys.executable, "-B", SKILLS + "docs-maintenance/scripts/check_docs.py"],
    "skills": [sys.executable, "-B", "tests/check_skills.py"],
    "validator": [sys.executable, "-B", "-m", "unittest", "discover", "-s", SKILLS + "skill-eval/tests"],
    "checks": [sys.executable, "-B", "-m", "unittest", "discover", "-s", "tests"],
    "test": [GO, "test", "-mod=readonly", "-count=1", "-timeout=90s", "./..."],
    "race": [GO, "test", "-mod=readonly", "-race", "-count=1", "./..."],
    "security": [sys.executable, "-B", "tests/security.py"],
    "e2e": ["bash", "tests/integration.sh", "e2e"],
    "coverage": ["bash", "tests/integration.sh", "coverage"],
    "benchmark": [sys.executable, "-B", "tests/benchmark.py"],
}
QUICK = ["format", "vet", "zsh", "architecture", "docs", "skills", "validator", "checks"]
# coverage 已在带插桩二进制上执行完整 E2E 和真实 zsh。
GROUPS = {"check": QUICK, "verify": QUICK + ["test", "race", "security", "coverage", "benchmark"]}


def run(steps):
    failed = False
    for name in steps:
        if failed:
            print("NOT_RUN", name)
            continue
        print("RUN", name, flush=True)
        env = dict(os.environ, CGO_ENABLED="1" if name == "race" else "0", GOWORK="off",
                   GOPROXY="off", GONOPROXY="none", GOTOOLCHAIN="local", GOFLAGS="-mod=readonly")
        try:
            result = subprocess.run(CHECKS[name], env=env, stdout=subprocess.PIPE if name == "format" else None)
            failed = result.returncode != 0
            if result.stdout:
                print(result.stdout.decode(), end="")
                failed = True
        except OSError as error:
            print(error, file=sys.stderr)
            failed = True
        print("FAILED" if failed else "PASSED", name, flush=True)
    return int(failed)


if __name__ == "__main__":
    target = sys.argv[1]
    raise SystemExit(run(GROUPS.get(target, [target])))
