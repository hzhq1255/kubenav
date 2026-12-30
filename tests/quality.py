"""本地和 CI 共用检查入口。返回非零时，后续必检项明确标为未执行。"""
import os
import json
import platform
import subprocess
import sys
import unittest
from pathlib import Path

import report


GO = os.getenv("GO", "go")
SKILLS = ".agents/skills/"
CHECKS = {
    "format": ["gofmt", "-l", "cmd", "internal", "tests/integration"],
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
GROUPS = {"check": QUICK, "verify": QUICK + ["test", "race", "coverage", "benchmark"]}


def python_checks():
    states = {}

    class Recorded(unittest.TextTestResult):
        def addSuccess(self, test):
            super().addSuccess(test)
            states['py:' + test.id()] = 'PASSED'

    result = unittest.TextTestRunner(resultclass=Recorded).run(unittest.defaultTestLoader.discover('tests'))
    for group, status in [(result.skipped, 'SKIPPED'), (result.errors, 'FAILED'), (result.failures, 'FAILED')]:
        for test, _ in group:
            states['py:' + test.id()] = status
    Path(os.environ['QUALITY_TESTS']).write_text(json.dumps(states))
    return int(not result.wasSuccessful())


def record_go(states, event):
    action, test = event['Action'], event.get('Test')
    if not test or action not in ('pass', 'skip', 'fail'):
        return
    # 跨命令测试迁出 internal 后，沿用冻结清单中的 go:integration 标识。
    package = event['Package']
    pkg = 'integration' if package.endswith('/tests/integration') else package.partition('/internal/')[2]
    parent, child, _ = test.partition('/')
    key = f'go:{pkg}.{parent}'
    if action == 'fail':
        states[key] = 'FAILED'
    elif action == 'skip' and states.get(key) != 'FAILED':
        states[key] = 'SKIPPED'
    elif not child:
        states.setdefault(key, 'PASSED')


def go_tests(env, record):
    command = CHECKS['test'].copy()
    command.insert(2, '-json')
    with subprocess.Popen(command, env=env, stdout=subprocess.PIPE, text=True) as proc:
        for line in proc.stdout:
            event = json.loads(line)
            if event['Action'] in ('output', 'build-output') and not event['Output'].startswith(('=== ', '--- PASS:')):
                print(event['Output'], end='')
            record_go(record['tests'], event)
        return proc.wait() != 0


def coverage_run(command, env, record):
    with subprocess.Popen(command, env=env, stderr=subprocess.PIPE, text=True) as proc:
        for line in proc.stderr:
            sys.stderr.write(line)
            if 'coverage meta-data emit failed' in line or 'coverage counter data emit failed' in line:
                record['warnings'] = ['Go 覆盖率写入异常，语句覆盖率可能漏计']
        return proc.wait() != 0


def run(steps, root=None):
    failed = False
    revision = report.source() if root else None
    for name in steps:
        if failed:
            print("NOT_RUN", name)
            continue
        print("RUN", name, flush=True)
        env = dict(os.environ, CGO_ENABLED="1" if name == "race" else "0", GOWORK="off",
                   GOPROXY="off", GONOPROXY="none", GOTOOLCHAIN="local", GOFLAGS="-mod=readonly")
        command = CHECKS[name]
        if root:
            file = root / (name + '.json')
            record = dict(step=name, batch=root.name, source=revision, status='NOT_RUN', tests={},
                          metrics={}, warnings=[])
            with file.open('x') as out:
                json.dump(record, out)
            details = root / (name + '-details.json')
            if name in ('security', 'coverage', 'benchmark'):
                env['QUALITY_DETAILS'] = str(details.resolve())
            if name == 'checks':
                command = [sys.executable, '-B', 'tests/quality.py', 'python-checks']
                env['QUALITY_TESTS'] = str(details)
            if name == 'coverage':
                env['QUALITY_E2E'] = str((root / 'e2e-batch').resolve())
        try:
            if root and name == 'test':
                failed = go_tests(env, record)
            elif root and name == 'coverage':
                failed = coverage_run(command, env, record)
            else:
                result = subprocess.run(command, env=env, stdout=subprocess.PIPE if name == 'format' else None)
                failed = result.returncode != 0
                if result.stdout:
                    print(result.stdout.decode(), end='')
                    failed = True
        except OSError as error:
            print(error, file=sys.stderr)
            failed = True
        if root:
            if name == 'checks' and details.exists():
                record['tests'] = json.loads(details.read_text())
            if name == 'coverage' and Path(env['QUALITY_E2E']).exists():
                batch = Path(env['QUALITY_E2E']).read_text()
                record['metrics']['E2E batch'] = batch
                for line in (report.RESULTS / batch / 'cases.jsonl').read_text().splitlines():
                    case = json.loads(line)
                    record['tests']['e2e:' + case['id']] = case['status'].upper()
            if name in ('coverage', 'security', 'benchmark') and details.exists():
                data = json.loads(details.read_text())
                record['metrics'][name] = data['metrics']
                record['warnings'].extend(data['warnings'])
            if name == 'format':
                record['metrics']['platform'] = platform.platform()
            if report.source() != revision:
                raise ValueError('检查期间工作区发生变化，请另建批次')
            record['status'] = 'FAILED' if failed else 'PASSED'
            file.write_text(json.dumps(record, indent=2) + '\n')
        print("FAILED" if failed else "PASSED", name, flush=True)
    return int(failed)


if __name__ == "__main__":
    target = sys.argv[1]
    if target == 'python-checks':
        raise SystemExit(python_checks())
    try:
        root = report.batch(target)
        if target == 'report':
            raise SystemExit(report.generate(root, GROUPS['verify']))
        code = run(GROUPS.get(target, [target]), root)
        if target == 'verify':
            code = report.generate(root, GROUPS['verify']) or code
        raise SystemExit(code)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        sys.exit(f'质量证据错误：{exc}')
