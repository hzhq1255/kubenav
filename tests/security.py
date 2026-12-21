"""扫描当前源码；只公开规则、公告编号与状态，不回显扫描器的源码片段。"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


BASE = "0fb12330bd66bafff7a5844ed87ebc0392ce776c"


def checked(args, cwd="."):
    result = subprocess.run(args, cwd=cwd, capture_output=True)
    if result.returncode:
        raise RuntimeError(f"{args[0]} 检查失败，退出码 {result.returncode}")
    return result.stdout


def findings(raw):
    # govulncheck 的 JSON 是连续对象；JSON 模式下命中时也返回 0。
    decoder = json.JSONDecoder()
    data = raw.decode()
    offset = 0
    symbols = set()
    config = None
    while offset < len(data):
        if data[offset].isspace():
            offset += 1
            continue
        message, offset = decoder.raw_decode(data, offset)
        if "config" in message:
            config = message["config"]
        if "finding" in message:
            finding = message["finding"]
            top = finding["trace"][0]
            if top.get("function"):
                symbols.add((finding["osv"], top["package"], top.get("receiver"), top["function"]))
    if not config or config.get("scan_level") != "symbol":
        raise ValueError("缺少符号级扫描配置")
    return config, symbols


def vulnerabilities():
    command = ["govulncheck", "-format", "json", "./..."]
    config, current = findings(checked(command))
    if not current:
        return
    with tempfile.TemporaryDirectory() as tmp:
        archive = checked(["git", "archive", BASE, "cmd", "internal", "go.mod", "go.sum"])
        subprocess.run(["tar", "-xf", "-"], cwd=tmp, input=archive, check=True)
        other, previous = findings(checked(command, tmp))
    if config != other:
        raise RuntimeError("扫描器、工具链或漏洞库版本不一致")
    old = current & previous
    if old:
        print("::warning::v0.4.1 同样命中的公告（发布前复核）：", *sorted({x[0] for x in old}))
    if current - previous:
        raise RuntimeError("新增可达漏洞：" + ", ".join(sorted({x[0] for x in current - previous})))


def static_analysis():
    raw = checked(["gosec", "-severity", "high", "-confidence", "high",
                   "-no-fail", "-fmt=json", "./..."])
    report = json.loads(raw)
    if report["Golang errors"] or not report["Stats"]["files"]:
        raise RuntimeError("gosec 未完整加载源码")
    if report["Issues"]:
        raise RuntimeError("gosec 高危命中：" + ", ".join(sorted({i["rule_id"] for i in report["Issues"]})))


def secrets():
    # 仅扫描版本控制范围和未忽略的新文件，不读取用户本地测试归档。
    files = checked(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"])
    with tempfile.TemporaryDirectory() as tmp:
        for filename in files.split(b"\0"):
            if not filename:
                continue
            src = Path(os.fsdecode(filename))
            if src.is_symlink() or not src.is_file():
                continue
            dest = Path(tmp) / src
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(src.read_bytes())
        checked(["gitleaks", "dir", "--redact", "--no-banner", "--exit-code", "10", tmp])


def main():
    failed = False
    for label, check in (("go mod verify", lambda: checked(["go", "mod", "verify"])),
                         ("gitleaks", secrets), ("gosec", static_analysis),
                         ("govulncheck", vulnerabilities)):
        try:
            check()
            print("PASSED", label)
        except (OSError, subprocess.SubprocessError, ValueError, KeyError, IndexError, RuntimeError) as e:
            reason = str(e) if isinstance(e, RuntimeError) else type(e).__name__
            print("FAILED", label, reason, file=sys.stderr)
            failed = True
    return int(failed)


if __name__ == "__main__":
    sys.exit(main())
