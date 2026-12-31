"""从仓库根运行 python3 -B <本脚本> <v0.6.2 二进制> <候选二进制>。"""
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

sys.path.insert(0, str(Path("tests").resolve()))
import e2e_scenarios as scenarios


class Comparison:
    def __init__(self, root):
        self.root = root
        self.env = {"HOME": str(root), "KUBENAV_HOME": str(root / "library"),
                    "PATH": os.environ["PATH"], "NO_COLOR": "1"}

    def check(self, condition, reason):
        if not condition:
            raise AssertionError(reason)


def compare(s, api, cluster):
    old, new = sys.argv[1:]
    for label in ("allowed", "legacy", "unsupported", "denied", "forbidden", "server-error"):
        config = scenarios.fixture(s.root / "external.yaml", label, cluster=cluster,
                                   server=f"https://127.0.0.1:{api.server_port}",
                                   auth={"token": f"{scenarios.SECRET}-{label}"})
        for fmt in ("json", "yaml"):
            results = []
            for binary in (old, new):
                proc = subprocess.run([binary, "probe", "-o", fmt], timeout=10,
                                      env=dict(s.env, KUBECONFIG=str(config)),
                                      stdin=subprocess.DEVNULL, capture_output=True)
                s.check(proc.returncode == int(label == "denied") and proc.stdout
                        and label.encode() in proc.stdout, (label, fmt, proc.returncode))
                if label == "unsupported":
                    s.check(b"unsupported" in proc.stdout and b"v1alpha1" in proc.stdout
                            and b"404" in proc.stdout, fmt)
                results.append((proc.stdout, proc.stderr, proc.returncode))
            s.check(results[0] == results[1], (label, fmt))
        print(label, "JSON/YAML OK")


if __name__ == "__main__":
    with TemporaryDirectory() as directory:
        scenarios.probe_cases = compare
        scenarios.probe_loopback(Comparison(Path(directory)))
