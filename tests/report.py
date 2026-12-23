"""只汇总同一批次的结构化证据，不执行测试或读取原始日志。"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


SPEC = Path('.agents/specs/2026-12-23-quality-closeout/issue.md')
RESULTS = Path('results')
LAST = RESULTS / 'last-verify'
CI_JOBS = ('packages', 'security', 'verify', 'e2e')
SCANNERS = ('go mod verify', 'gitleaks', 'gosec', 'govulncheck')


def source():
    def git(*args):
        return subprocess.check_output(['git', *args])

    sha = git('rev-parse', 'HEAD').decode().strip()
    diff = git('diff', '--no-ext-diff', '--binary', 'HEAD')
    extra = git('ls-files', '-z', '--others', '--exclude-standard')
    digest = hashlib.sha256(diff)
    for name in extra.split(b'\0'):
        if name:
            path = Path(os.fsdecode(name))
            data = os.readlink(name) if path.is_symlink() else path.read_bytes()
            mode = path.lstat().st_mode.to_bytes(4, 'big')
            digest.update(name + b'\0' + mode + hashlib.sha256(data).digest())
    return dict(sha=sha, dirty=bool(diff or extra), changes=digest.hexdigest())


def batch(target):
    key = os.getenv('QUALITY_BATCH')
    if not key and target == 'report':
        key = LAST.read_text().strip()
    if key:
        if not re.fullmatch(r'[\w-]+', key):
            raise ValueError('QUALITY_BATCH 只允许字母、数字、下划线和短横线')
        root = RESULTS / ('quality-' + key)
        if target != 'report':
            root.mkdir(parents=True, exist_ok=True)
    elif target == 'verify':
        RESULTS.mkdir(exist_ok=True)
        root = Path(tempfile.mkdtemp(prefix='quality-', dir=RESULTS))
        LAST.write_text(root.name.removeprefix('quality-') + '\n')
    else:
        return None
    print('质量批次：', root, flush=True)
    return root


def trace(spec, evidence):
    match = re.search(r'^冻结需求：(.+)$', spec, re.M)
    frozen = match[1].split() if match else []
    if not frozen or len(set(frozen)) != len(frozen):
        raise ValueError('冻结需求为空或重复')
    rows = {}
    table = False
    for line in spec.splitlines():
        cells = [s.strip() for s in line.strip().strip('|').split('|')]
        if not table:
            table = cells == ['验收 ID', '验收条件', '证据']
            continue
        if len(cells) == 3 and all(re.fullmatch(r':?-{3,}:?', c) for c in cells):
            continue
        if len(cells) != 3:
            raise ValueError('验收表格式错误：' + line)
        key, label, refs = cells
        req = key.partition('-')[0]
        if req not in frozen or not re.fullmatch(r'[A-Z]+\d+-AC\d+', key) or key in rows or not label:
            raise ValueError('验收 ID 无效或重复：' + key)
        states = {ref: evidence.get(ref, 'NOT_RUN') for ref in refs.split() if ref != '-'}
        status = next((v for v in ('FAILED', 'SKIPPED', 'NOT_RUN') if v in states.values()),
                      'PASSED' if states and set(states.values()) == {'PASSED'} else 'UNCOVERED')
        rows[key] = dict(condition=label, status=status, evidence=states)
    if not rows:
        raise ValueError('未找到验收清单')
    requirements = {}
    for req in frozen:
        items = [v for k, v in rows.items() if k.startswith(req + '-')]
        requirements[req] = 'UNCOVERED' if not items else (
            'PASSED' if all(v['status'] == 'PASSED' for v in items) else 'BLOCKED')
    return requirements, rows


def summarize(root, steps, revision, spec, cases):
    checks, evidence, metrics, warnings = {}, {}, {}, []
    required = list(steps)
    ci = root.name.startswith('quality-ci-')
    if 'security' not in required and (ci or (root / 'security.json').exists()):
        required.append('security')
    if ci:
        required.append('jobs')
    for step in required:
        file = root / (step + '.json')
        if not file.exists():
            checks[step] = 'NOT_RUN'
            continue
        record = json.loads(file.read_text())
        if (record['source'], record['batch'], record['step']) != (revision, root.name, step):
            raise ValueError('来源或批次不匹配：' + step)
        checks[step] = record['status']
        if step == 'jobs':
            for job in CI_JOBS:
                state = record['jobs'].get(job, 'not_run')
                checks['ci:' + job] = 'PASSED' if state == 'success' else 'BLOCKED'
        if step == 'security' and checks[step] == 'PASSED':
            statuses = record['metrics'].get('security', {})
            if any(statuses.get(key) != 'PASSED' for key in SCANNERS):
                checks[step] = 'MISSING_OR_FAILED_SCAN'
        prefix = {'checks': 'py:', 'test': 'go:', 'coverage': 'e2e:'}.get(step)
        if prefix:
            evidence.update({k: v for k, v in record['tests'].items() if k.startswith(prefix)})
        if step in ('coverage', 'security', 'benchmark') and not record['metrics'].get(step) and checks[step] == 'PASSED':
            checks[step] = 'MISSING_EVIDENCE'
        metrics.update(record.get('metrics', {}))
        warnings.extend(record.get('warnings', []))
    requirements, rows = trace(spec, evidence)
    e2e = {key: evidence.get('e2e:' + key, 'NOT_RUN') for key in cases}
    blockers = [key for group in (checks, requirements, e2e) for key, state in group.items() if state != 'PASSED']
    if 'security' not in checks:
        checks['security'] = 'NOT_RUN'
        warnings.append('本地未执行安全扫描，发布以 CI 安全门禁为准')
    return dict(batch=root.name, scope='ci' if ci else 'local', source=revision, spec=str(SPEC), checks=checks,
                requirements=requirements, acceptance=rows, e2e=e2e, metrics=metrics,
                warnings=warnings, blockers=blockers, conclusion='BLOCKED' if blockers else 'PASSED')


def write(root, data):
    def ratio(group):
        states = list(data[group].values())
        return f"{states.count('PASSED')}/{len(states)}"

    mapped = sum(bool(row['evidence']) for row in data['acceptance'].values())
    verified = sum(row['status'] == 'PASSED' for row in data['acceptance'].values())
    total = len(data['acceptance'])
    lines = [f"## KubeNav · {data['scope']} · {data['conclusion']}", '',
             f"`{data['batch']}` · `{data['source']['sha']}` · dirty={data['source']['dirty']}",
             '', f"需求通过 {ratio('requirements')} · 验收关联 {mapped}/{total} · 验收通过 {verified}/{total} · E2E 通过 {ratio('e2e')}", '',
             '检查 | 状态', '---|---']
    lines.extend(f'{k} | {v}' for k, v in data['checks'].items())
    lines.extend(['', '验收 | 状态 | 证据', '---|---|---'])
    for key, row in data['acceptance'].items():
        refs = ' '.join(f'`{k}`:{v}' for k, v in row['evidence'].items())
        lines.append(f"{key} {row['condition']} | {row['status']} | {refs}")
    lines.extend(['', '阻断：' + (', '.join(data['blockers']) or '无'), ''])
    lines.extend('- ' + msg for msg in data['warnings'])
    for k, v in data['metrics'].items():
        lines.append(f'- {k}: `{json.dumps(v, ensure_ascii=False)}`')
    (root / 'report.json').write_text(json.dumps(data, indent=2, ensure_ascii=False) + '\n')
    (root / 'report.md').write_text('\n'.join(lines) + '\n')
    print('\n'.join(lines))
    return int(bool(data['blockers']))


def generate(root, steps):
    cases = [json.loads(line)['id'] for line in Path('tests/e2e-cases.jsonl').read_text().splitlines()]
    revision = source()
    if os.getenv('QUALITY_JOBS') and root.name.startswith('quality-ci-'):
        jobs = {k: v['result'] for k, v in json.loads(os.environ['QUALITY_JOBS']).items()}
        with (root / 'jobs.json').open('x') as out:
            json.dump(dict(batch=root.name, source=revision, step='jobs', status='PASSED', jobs=jobs), out)
    return write(root, summarize(root, steps, revision, SPEC.read_text(), cases))
