"""扫描当前源码；只公开规则、公告编号与状态，不回显扫描器的源码片段。"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


BASE = "0fb12330bd66bafff7a5844ed87ebc0392ce776c"
TOOLS = {
    'golang.org/x/vuln/cmd/govulncheck': 'v1.11.0',
    'github.com/securego/gosec/v2/cmd/gosec': 'v2.30.0',
    'github.com/zricethezav/gitleaks/v8': 'v8.30.1',
}


def tools(install):
    go = os.getenv('GO', 'go')
    dest = Path.cwd() / '.tools/bin'
    if install:
        dest.mkdir(parents=True, exist_ok=True)
    failed = False
    for package, version in TOOLS.items():
        name = 'gitleaks' if package.endswith('/v8') else package.rsplit('/', 1)[1]
        binary = dest / name
        ok = pinned(go, binary, package, version)
        if not ok and install:
            print('Installing', package + '@' + version, flush=True)
            subprocess.run([go, 'install', package + '@' + version], check=True,
                           env=dict(os.environ, GOBIN=str(dest), GOWORK='off'))
            ok = pinned(go, binary, package, version)
        print('OK' if ok else 'Missing or wrong version:', name, version)
        failed |= not ok
    if failed:
        print('Run make tools to install the pinned scanners.', file=sys.stderr)
    return int(failed)


def pinned(go, binary, package, version):
    if not binary.is_file() or not os.access(binary, os.X_OK):
        return False
    info = subprocess.run([go, 'version', '-m', binary], capture_output=True, text=True,
                          env=dict(os.environ, GOTOOLCHAIN='local', GOWORK='off', GOPROXY='off'))
    fields = [line.split() for line in info.stdout.splitlines()]
    return (info.returncode == 0 and ['path', package] in fields and
            any(len(row) >= 3 and row[0] == 'mod' and row[2] == version for row in fields))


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
    return sorted({x[0] for x in old})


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
    statuses, warnings = {}, []
    for label, check in (("go mod verify", lambda: checked(["go", "mod", "verify"])),
                         ("gitleaks", secrets), ("gosec", static_analysis),
                         ("govulncheck", vulnerabilities)):
        try:
            result = check()
            if label == 'govulncheck' and result:
                warnings.append('历史公告需复核：' + ', '.join(result))
            statuses[label] = 'PASSED'
            print("PASSED", label)
        except (OSError, subprocess.SubprocessError, ValueError, KeyError, IndexError, RuntimeError) as e:
            reason = str(e) if isinstance(e, RuntimeError) else type(e).__name__
            print("FAILED", label, reason, file=sys.stderr)
            failed = True
            statuses[label] = 'FAILED'
    if os.getenv('QUALITY_DETAILS'):
        Path(os.environ['QUALITY_DETAILS']).write_text(json.dumps(dict(metrics=statuses, warnings=warnings)))
    return int(failed)


if __name__ == "__main__":
    if sys.argv[1:] in (['tools'], ['tools-check']):
        sys.exit(tools(sys.argv[1] == 'tools'))
    sys.exit(main())
