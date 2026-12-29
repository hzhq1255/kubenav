"""冻结清单、跨批次拒绝和不完整证据回归。"""
from contextlib import redirect_stdout
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import report
import quality


HEADER = '| 验收 ID | 验收条件 | 证据 |\n'
SPEC = '冻结需求：Q1\n' + HEADER + '| Q1-AC01 | 同时验证 | go:pkg.TestA e2e:one |'


class ReportTests(unittest.TestCase):
    def test_trace(self):
        for state in ('PASSED', 'FAILED', 'SKIPPED', 'NOT_RUN'):
            req, rows = report.trace(SPEC, {'go:pkg.TestA': 'PASSED', 'e2e:one': state})
            self.assertEqual(rows['Q1-AC01']['status'], state)
            self.assertEqual(req['Q1'] == 'PASSED', state == 'PASSED')
        req, rows = report.trace('冻结需求：Q1 Q2\n' + HEADER + '| Q1-AC01 | 缺证据 | - |', {})
        self.assertEqual(req['Q2'], 'UNCOVERED')
        self.assertEqual(rows['Q1-AC01']['status'], 'UNCOVERED')
        with self.assertRaises(ValueError):
            report.trace(SPEC + '\n' + SPEC.splitlines()[-1], {})
        _, rows = report.trace(SPEC + '\n|Q1-AC02|其他|go:pkg.TestB|', {})
        self.assertEqual(rows['Q1-AC02']['status'], 'NOT_RUN')
        with self.assertRaises(ValueError):
            report.trace(SPEC + '\n|Q1-AC02|缺列|', {})
        states = {}
        for test, action in [('TestA/session', 'skip'), ('TestA', 'pass')]:
            quality.record_go(states, dict(Package='mod/internal/pkg', Test=test, Action=action))
        self.assertEqual(states, {'go:pkg.TestA': 'SKIPPED'})
        req, rows = report.trace(report.SPEC.read_text(), {})
        self.assertTrue(all(any(k.startswith(r + '-') for k in rows) for r in req))
        self.assertTrue(all(row['evidence'] for row in rows.values()))

    def test_integration_keeps_evidence_ids(self):
        states = {}
        for package, test, action in [
            ('mod/tests/integration', 'TestImport/ssh', 'fail'),
            ('mod/tests/integration', 'TestImport', 'pass'),
            ('mod/tests/integration', 'TestProbe', 'pass'),
            ('mod/internal/commands/import', 'TestImport', 'pass'),
        ]:
            quality.record_go(states, dict(Package=package, Test=test, Action=action))
        self.assertEqual(states, {
            'go:integration.TestImport': 'FAILED',
            'go:integration.TestProbe': 'PASSED',
            'go:commands/import.TestImport': 'PASSED',
        })

    def test_frozen_go_references_follow_package_moves(self):
        # 只检查清单能定位测试；是否通过仍由同批执行结果决定。
        _, rows = report.trace(report.SPEC.read_text(), {})
        refs = {ref for row in rows.values() for ref in row['evidence'] if ref.startswith('go:')}
        self.assertTrue(refs)
        declarations = set()
        for root, base in [(Path('internal'), 'internal'), (Path('tests/integration'), 'tests')]:
            for path in root.rglob('*_test.go'):
                package = path.parent.relative_to(base).as_posix()
                for line in path.read_text().splitlines():
                    if line.startswith('func Test'):
                        name = line[5:].partition('(')[0]
                        declarations.add(f'go:{package}.{name}')
        self.assertEqual(sorted(refs - declarations), [])

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.rev = dict(sha='test', dirty=True, changes='a')
        self.record = dict(source=self.rev, batch=self.root.name, step='test', status='PASSED',
                           tests={'go:pkg.TestA': 'PASSED'}, metrics={}, warnings=['告警'])
        (self.root / 'test.json').write_text(json.dumps(self.record))

    def test_report(self):
        def build():
            return report.summarize(self.root, ['test', 'coverage'], self.rev, SPEC, ['one'])
        with patch('subprocess.run', side_effect=AssertionError), redirect_stdout(io.StringIO()):
            self.assertEqual(report.write(self.root, build()), 1)
            self.assertIn('NOT_RUN', (self.root / 'report.md').read_text())
            rec = dict(self.record, step='coverage', tests={'e2e:one': 'PASSED'}, metrics={'coverage': {'Go': '90%'}})
            (self.root / 'coverage.json').write_text(json.dumps(rec))
            self.assertEqual(report.write(self.root, build()), 0)
            data = json.loads((self.root / 'report.json').read_text())
            self.assertEqual(data['conclusion'], 'PASSED')
            self.assertEqual(data['scope'], 'local')
            self.assertEqual(data['checks']['security'], 'NOT_RUN')
            self.assertNotIn('security', quality.GROUPS['verify'])
            (self.root / 'security.json').write_text(json.dumps(dict(self.record, step='security', status='FAILED')))
            self.assertIn('security', build()['blockers'])
            self.assertIn('告警', (self.root / 'report.md').read_text())
            self.assertEqual(data['requirements'], {'Q1': 'PASSED'})
            rec['metrics'] = {}
            (self.root / 'coverage.json').write_text(json.dumps(rec))
            self.assertIn('coverage', build()['blockers'])

    def test_provenance(self):
        helper = self.root / 'helper'
        helper.write_text('target')
        helper.chmod(0o644)
        with patch('report.subprocess.check_output', side_effect=[b'test', b'', os.fsencode(helper)] * 3):
            original = report.source()
            helper.chmod(0o755)
            executable = report.source()
            helper.unlink()
            helper.symlink_to('target')
            link = report.source()
        self.assertEqual(len({r['changes'] for r in (original, executable, link)}), 3)
        (self.root / 'test.json').write_text(json.dumps(dict(self.record, source=original)))
        with self.assertRaises(ValueError):
            report.summarize(self.root, ['test'], executable, SPEC, ['one'])
        for change in (dict(batch='old'), dict(source=dict(self.rev, changes='b')), dict(step='race')):
            (self.root / 'test.json').write_text(json.dumps(dict(self.record, **change)))
            with self.assertRaises(ValueError):
                report.summarize(self.root, ['test'], self.rev, SPEC, ['one'])

    def test_scans_and_ci_replay(self):
        root = self.root / 'quality-ci-1-1'
        root.mkdir()

        def gates():
            return report.summarize(root, [], self.rev, SPEC, ['one'])['checks']

        self.assertEqual(gates()['security'], 'NOT_RUN')
        self.assertIn('security', report.summarize(root, [], self.rev, SPEC, ['one'])['blockers'])
        scans = {key: 'PASSED' for key in report.SCANNERS}
        rec = dict(self.record, batch=root.name, step='security', metrics={'security': scans})
        (root / 'security.json').write_text(json.dumps(rec))
        self.assertEqual(gates(), {'security': 'PASSED', 'jobs': 'NOT_RUN'})
        jobs = {job: 'success' for job in report.CI_JOBS}
        jobs['verify'] = 'failure'
        (root / 'jobs.json').write_text(json.dumps(dict(rec, step='jobs', jobs=jobs)))
        self.assertEqual(gates()['ci:verify'], 'BLOCKED')
        for value in ({}, dict(scans, gosec='FAILED')):
            rec['metrics']['security'] = value
            (root / 'security.json').write_text(json.dumps(rec))
            self.assertNotEqual(gates()['security'], 'PASSED')
