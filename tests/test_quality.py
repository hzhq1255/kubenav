"""质量入口的失败路径。测试只使用临时样例，不依赖扫描器安装状态。"""
from contextlib import redirect_stdout, redirect_stderr
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import benchmark
import check_skills
import coverage
import e2e
import quality
import security

sys.path.insert(0, str(check_skills.DEV / "architecture-review/scripts"))
import check_boundaries as boundaries
sys.path.insert(0, str(check_skills.DEV / "docs-maintenance/scripts"))
import release_diff


class QualityTests(unittest.TestCase):
    def test_release_diff_reviews_both_skill_roots(self):
        for group, root in (("skill", "skills/kubenav/"), ("maintenance-skill", ".agents/skills/")):
            other = ".agents/skills/" if group == "skill" else "skills/kubenav/"
            path = root + ("release/SKILL.md" if group == "maintenance-skill" else "SKILL.md")
            output = io.StringIO()
            with patch.object(sys, "argv", ["release_diff.py", "--from", "base"]), \
                    patch.object(release_diff, "git", return_value=f"M\t{path}\n"), redirect_stdout(output):
                self.assertEqual(release_diff.main(), 0)
            self.assertIn(f"[{group}] 1 个文件", output.getvalue())
            self.assertIn(f"没有 {other} diff", output.getvalue())
            self.assertNotIn(f"没有 {root} diff", output.getvalue())

    def test_integration_layout(self):
        # 保证 go:integration 只对应一个纯测试包。
        self.assertFalse(Path('internal/integration').exists())
        files = list(Path('tests/integration').rglob('*.go'))
        self.assertTrue(files)
        for path in files:
            self.assertEqual(path.parent, Path('tests/integration'))
            self.assertTrue(path.name.endswith('_test.go'), path)

    def test_command_layout(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            command = root / "backup"
            command.mkdir()
            (root / "zsh").mkdir()
            (root / "zsh" / "shortcut.go").touch()
            (root / "testdata").mkdir()
            (command / "preview.go").touch()
            (command / "preview_test.go").touch()
            for name in ("command.go", "command_test.go"):
                path = command / name
                self.assertIn(path, boundaries.missing_command_files(root))
                path.touch()
            self.assertEqual(boundaries.missing_command_files(root), [])

    def test_manual_cases_are_separate(self):
        cases = e2e.read_cases(e2e.ROOT / "tests/e2e-manual.jsonl")
        ids = [case["id"] for case in cases]
        self.assertTrue(ids)
        self.assertEqual(len(ids), len(set(ids)))
        self.assertTrue(set(ids).isdisjoint(e2e.SCENARIOS))

    def test_scanner_tools(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(Path, 'cwd', return_value=Path(tmp)), \
                patch.dict(security.TOOLS, {'example.org/cmd/demo': 'v1.0.0'}, clear=True), \
                patch('security.subprocess.run') as run, redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            self.assertEqual(security.tools(False), 1)
            run.assert_not_called()
            binary = Path(tmp) / '.tools/bin/demo'
            self.assertFalse(binary.parent.exists())

            def fake_go(args, **kwargs):
                if args[1] == 'install':
                    self.assertEqual(args[2], 'example.org/cmd/demo@v1.0.0')
                    self.assertEqual(kwargs['env']['GOBIN'], str(binary.parent))
                    binary.write_text('v1.0.0')
                    binary.chmod(0o700)
                else:
                    self.assertEqual(args[1:3], ['version', '-m'])
                    self.assertEqual(kwargs['env']['GOTOOLCHAIN'], 'local')
                    self.assertEqual(kwargs['env']['GOWORK'], 'off')
                    self.assertEqual(kwargs['env']['GOPROXY'], 'off')
                return subprocess.CompletedProcess(args, 0, 'path example.org/cmd/demo\nmod example.org ' + binary.read_text())

            run.side_effect = fake_go
            self.assertEqual(security.tools(True), 0)
            run.reset_mock()
            self.assertEqual(security.tools(True), 0)
            self.assertEqual(run.call_count, 1)
            binary.write_text('v0.9.0')
            self.assertEqual(security.tools(False), 1)
            self.assertEqual(security.tools(True), 0)

    def test_missing_history(self):
        script = Path(__file__).resolve().with_name("integration.sh")
        with tempfile.TemporaryDirectory() as tmp:
            subprocess.run(["git", "init", "-q"], cwd=tmp, check=True)
            result = subprocess.run(["bash", script, "e2e"], cwd=tmp, capture_output=True)
            self.assertEqual(result.returncode, 1)
            self.assertRegex(result.stderr.decode(), r"缺少历史提交 [0-9a-f]{40}，请补齐 Git 历史")

    def test_required_failure(self):
        tasks = {"good": [sys.executable, "-c", "pass"],
                 "bad": [sys.executable, "-c", "raise SystemExit(4)"],
                 "later": ["not-invoked"]}
        log = io.StringIO()
        with patch.dict(quality.CHECKS, tasks), redirect_stdout(log):
            self.assertEqual(quality.run(["good"]), 0)
            self.assertNotEqual(quality.run(tasks), 0)
        for status in ("PASSED good", "FAILED bad", "NOT_RUN later"):
            self.assertIn(status, log.getvalue())

    def test_dependency_gate(self):
        prefix = boundaries.INTERNAL
        for pkg, dep, status in [
            ("common/errs", "errors", 0),
            ("common/errs", "github.com/spf13/cobra", 1),
            ("common/errs", prefix + "common/i18n", 1),
            ("common/i18n", prefix + "common/errs", 1),
            ("common/i18n", "github.com/spf13/cobra", 1),
            ("interaction", prefix + "common/errs", 0),
            ("cli", prefix + "common/errs", 0),
            ("cli/process", prefix + "common/errs", 0),
            ("cli/console", prefix + "common/errs", 0),
            ("cli/selector", prefix + "common/errs", 0),
            ("cli/view", prefix + "common/errs", 1),
            ("protocol", prefix + "common/errs", 1),
            ("cli/output", prefix + "cli/view", 0),
            ("cli/output", prefix + "protocol", 0),
            ("cli/output", prefix + "common/errs", 0),
            ("cli/output", prefix + "cli/console", 1),
            ("cli/output", prefix + "cli/selector", 1),
            ("cli/output", prefix + "cli", 1),
            ("cli/output", prefix + "activation", 1),
            ("cli/output", prefix + "commands", 1),
            ("cli/output", prefix + "tui", 1),
            ("cli/output", prefix + "storage", 1),
            ("cli/view", prefix + "cli/output", 1),
            ("cli/console", prefix + "cli/output", 0),
            ("cli/selector", prefix + "cli/output", 0),
            ("cli/process", prefix + "cli/output", 0),
            ("tui", prefix + "cli/output", 1),
            ("protocol", prefix + "cli/output", 1),
            ("environment", prefix + "cli/output", 1),
            ("importing", boundaries.MODULE + "/tests/integration", 1),
            ("tui", boundaries.MODULE + "/testdata/sshfixture", 1),
            ("importing", boundaries.MODULE + "/tests", 1),
            ("importing", boundaries.MODULE + "/testdata", 1),
            ("importing", prefix + "importing/testdata/fixture", 1),
            ("importing", boundaries.MODULE + "/testdatax", 0),
            ("environment", prefix + "storage", 0),
            ("common/localfs", prefix + "storage", 1),
            ("settings", prefix + "storage", 0),
            ("settings", prefix + "common/errs", 0),
            ("settings", prefix + "common/i18n", 0),
            ("settings", prefix + "common/localfs", 0),
            ("settings", prefix + "commands", 1),
            ("settings", prefix + "activation", 1),
            ("commands", prefix + "settings", 0),
            ("commands", prefix + "wiring", 0),
            ("terminal", prefix + "settings", 1),
            ("terminal", prefix + "wiring", 1),
            ("terminal", prefix + "storage", 1),
            ("wiring", prefix + "storage", 0),
            ("wiring", prefix + "activation", 0),
            ("wiring", prefix + "commands", 1),
            ("wiring", prefix + "tui", 1),
            ("wiring", prefix + "cli", 1),
            ("commands/use", prefix + "wiring", 1),
            ("activation", prefix + "wiring", 1),
            ("commands/use", prefix + "settings", 1),
            ("common/render", prefix + "kube", 1),
            ("common/i18n", prefix + "kube", 1),
            ("common/i18n", prefix + "interaction", 1),
            ("interaction", prefix + "kube", 0),
            ("common/i18n", prefix + "probe", 1),
            ("common/i18n", prefix + "terminal", 1),
            ("activation", prefix + "common/localfs", 0),
            ("activation", prefix + "common/render", 1),
            ("probe", prefix + "common/i18n", 1),
            ("commands", prefix + "common/render", 0),
            ("commands", prefix + "presentation", 0),
            ("tui", prefix + "presentation", 0),
            ("presentation", prefix + "common/render", 0),
            ("presentation", prefix + "common/i18n", 0),
            ("presentation", prefix + "common/localfs", 1),
            ("presentation", prefix + "ui/completion", 1),
            ("cli/console", prefix + "ui/completion", 0),
            ("tui", prefix + "ui/completion", 0),
            ("commands/import", prefix + "ui/completion", 1),
            ("importing", prefix + "ui/completion", 1),
            ("interaction", prefix + "ui/completion", 1),
            ("ui/completion", prefix + "presentation", 0),
            ("ui/completion", prefix + "common/localfs", 0),
            ("ui/completion", prefix + "common/i18n", 0),
            ("ui/completion", prefix + "common/render", 0),
            ("ui/completion", prefix + "storage", 1),
            ("ui/completion", prefix + "importing", 1),
            ("ui/completion", prefix + "cli/console", 1),
            ("ui/completion", prefix + "tui", 1),
            ("presentation", prefix + "tui", 1),
            ("presentation", prefix + "commands/import", 1),
            ("presentation", prefix + "storage", 1),
            ("importing", prefix + "presentation", 1),
            ("environment", prefix + "tui", 1),
            ("tui", prefix + "commands/import", 1),
            ("tui", prefix + "commands", 1),
            ("tui/dialog", prefix + "commands/import", 1),
            ("tui", prefix + "importing", 0),
            ("tui", prefix + "interaction", 0),
            ("commands", prefix + "commands/tui", 0),
            ("commands/tui", prefix + "tui", 0),
            ("commands", prefix + "tui", 1),
            ("commands/use", prefix + "tui", 1),
            ("tui", prefix + "terminal", 1),
            ("tui", prefix + "protocol", 1),
            ("tui", "github.com/spf13/cobra", 1),
            ("tui", "github.com/rivo/tview", 0),
            ("commands/import", prefix + "interaction", 0),
            ("interaction", prefix + "importing", 0),
            ("interaction", prefix + "presentation", 0),
            ("interaction", prefix + "storage", 1),
            ("interaction", prefix + "tui", 1),
            ("interaction", prefix + "commands/import", 1),
            ("interaction", prefix + "protocol", 1),
            ("interaction", "github.com/spf13/cobra", 1),
            ("interaction", "github.com/rivo/tview", 1),
            ("probe", prefix + "interaction", 1),
            ("commands", prefix + "protocol", 0),
            ("commands", prefix + "storage", 1),
            ("commands/ls", prefix + "protocol", 0),
            ("commands", prefix + "commands/ls", 0),
            ("commands/show", prefix + "cli", 0),
            ("commands/show", prefix + "storage", 1),
            ("commands/ls", prefix + "storage", 1),
            ("cli", prefix + "protocol", 0),
            ("cli/view", prefix + "interaction", 0),
            ("cli/view", prefix + "presentation", 0),
            ("cli/view", prefix + "common/i18n", 0),
            ("cli/view", prefix + "common/render", 0),
            ("cli/view", prefix + "protocol", 1),
            ("cli/view", prefix + "commands/ls", 1),
            ("cli/view", prefix + "storage", 1),
            ("cli/view", prefix + "terminal", 1),
            ("cli/view", prefix + "environment", 1),
            ("commands/ls", prefix + "cli/view", 0),
            ("tui", prefix + "cli/view", 1),
            ("commands", prefix + "cli/selector", 0),
            ("cli/selector", prefix + "environment", 0),
            ("cli/selector", prefix + "activation", 0),
            ("cli/selector", prefix + "kube", 0),
            ("cli/selector", prefix + "interaction", 0),
            ("cli/selector", prefix + "presentation", 0),
            ("cli/selector", prefix + "common/render", 0),
            ("cli/selector", prefix + "common/i18n", 0),
            ("cli/selector", prefix + "terminal", 1),
            ("cli/selector", prefix + "storage", 1),
            ("cli/selector", prefix + "commands/use", 1),
            ("cli/selector", prefix + "protocol", 1),
            ("cli/selector", prefix + "tui", 1),
            ("cli/selector", prefix + "cli/view", 0),
            ("cli/selector", prefix + "cli/console", 0),
            ("cli/selector", prefix + "cli", 1),
            ("tui", prefix + "cli/selector", 1),
            ("commands", prefix + "cli/console", 0),
            ("cli/process", prefix + "activation", 0),
            ("cli/process", prefix + "cli/view", 0),
            ("cli/process", prefix + "cli/console", 1),
            ("cli/process", prefix + "protocol", 1),
            ("cli/process", prefix + "storage", 1),
            ("cli/console", prefix + "cli/view", 0),
            ("cli/console", prefix + "common/i18n", 0),
            ("cli/console", prefix + "common/render", 0),
            ("cli/console", prefix + "presentation", 0),
            ("cli/console", prefix + "interaction", 0),
            ("cli/console", prefix + "environment/model", 0),
            ("cli/console", prefix + "environment", 1),
            ("cli/console", prefix + "protocol", 1),
            ("cli/console", prefix + "cli/selector", 1),
            ("cli/console", prefix + "terminal", 1),
            ("cli/console", prefix + "commands/import", 1),
            ("cli/console", prefix + "storage", 1),
            ("tui", prefix + "cli/console", 1),
            ("cli", prefix + "commands", 1),
            ("cli", prefix + "storage", 1),
            ("cli", prefix + "environment", 1),
            ("interaction", prefix + "cli", 1),
            ("tui", prefix + "cli", 1),
            ("environment", prefix + "cli", 1),
            ("protocol", prefix + "environment/model", 0),
            ("protocol", prefix + "activation", 0),
            ("protocol", prefix + "probe", 0),
            ("protocol", prefix + "kube", 0),
            ("protocol", prefix + "storage", 1),
            ("protocol", prefix + "common/i18n", 1),
            ("protocol", prefix + "interaction", 1),
            ("protocol", prefix + "commands/show", 1),
            ("protocol", prefix + "tui", 1),
            ("protocol", prefix + "presentation", 1),
            ("protocol", "github.com/spf13/cobra", 1),
            ("environment", prefix + "protocol", 1),
            ("probe", prefix + "protocol", 1),
            ("presentation", prefix + "interaction", 1),
            ("presentation", prefix + "commands", 1),
            ("presentation", prefix + "importing", 1),
            ("presentation/input", prefix + "importing/ssh", 1),
            ("importing", prefix + "presentation/sub", 1),
            ("importing/ssh", prefix + "tui/dialog", 1),
            ("activation", prefix + "commands", 1),
            ("commands/import", prefix + "commands", 1),
            ("environment", prefix + "activation", 1),
            ("activation", prefix + "environment", 0),
            ("activation", prefix + "storage", 0),
            ("activation", prefix + "commands/probe", 1),
            ("activation", prefix + "terminal", 1),
            ("commands/transfer", prefix + "commands/probe", 1),
            ("backup", prefix + "environment", 0),
            ("backup", prefix + "storage", 0),
            ("backup", prefix + "commands/restore", 1),
            ("backup", prefix + "activation", 1),
            ("backup", prefix + "importing", 1),
            ("backup", prefix + "probe", 1),
            ("environment", prefix + "backup", 1),
            ("activation", prefix + "backup", 1),
            ("activation", prefix + "importing", 1),
            ("importing", prefix + "backup", 1),
            ("probe", prefix + "backup", 1),
            ("importing", prefix + "environment/model", 0),
            ("importing", prefix + "environment", 0),
            ("importing", prefix + "activation", 1),
            ("importing", prefix + "commands/probe", 1),
            ("importing", prefix + "probe", 1),
            ("probe", prefix + "importing", 1),
            ("importing", prefix + "terminal", 1),
            ("environment", prefix + "importing", 1),
            ("environment/model", "strings", 0),
            ("environment/model", "example.com/lib", 1),
            ("environment/model", prefix + "storage", 1),
            ("storage", prefix + "environment/model", 0),
            ("storage", prefix + "environment", 1),
            ("storage", prefix + "importing", 1),
            ("storage", "database/sql", 0),
            ("storage", "modernc.org/sqlite", 0),
            ("storage", prefix + "activation", 1),
            ("storage", prefix + "terminal", 1),
            ("probe", "database/sql", 1),
            ("probe", prefix + "commands/transfer", 1),
            ("probe", prefix + "activation", 1),
            ("probe", prefix + "environment", 0),
            ("probe", prefix + "terminal", 1),
            ("environment", prefix + "probe", 1),
            ("activation", prefix + "probe", 1),
            ("terminal", "modernc.org/sqlite", 1),
            ("commands", "modernc.org/sqlite", 1),
        ]:
            with self.subTest(pkg=pkg, dep=dep), redirect_stderr(io.StringIO()), \
                    patch.object(boundaries, "go_list", return_value={prefix + pkg: [dep]}):
                self.assertEqual(boundaries.main(), status)

    def test_main_only_imports_command_root(self):
        main = boundaries.MODULE + "/cmd/kubenav"
        for dep in ("commands", "commands/use", "terminal", "storage", "wiring"):
            with self.subTest(dep=dep):
                self.assertEqual(boundaries.forbidden(main, [boundaries.INTERNAL + dep]),
                                 [] if dep == "commands" else [boundaries.INTERNAL + dep])

    def test_coverage_exit_and_regression(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "toolchain.json").write_text('{"GOOS":"linux","GOARCH":"amd64"}')
            for name in ("unit", "e2e", "zsh"):
                (root / f"{name}.out").write_text(
                    "mode: set\ninternal/storage/a.go:1.1,2.1 9 1\ninternal/storage/a.go:3.1,4.1 1 0\n")
            with redirect_stdout(io.StringIO()) as log:
                self.assertEqual(coverage.report(root, strict=True), 0)
            self.assertIn("Changed blocks: N/A", log.getvalue())
            self.assertIn("Combined vs base: N/A", log.getvalue())
            base = root / "base.json"
            data = json.loads((root / "summary.json").read_text())
            for protocol, comparable in ((2, True), (1, False)):
                data["conditions"]["protocol"] = protocol
                base.write_text(json.dumps(data))
                with redirect_stdout(io.StringIO()) as log:
                    coverage.report(root, baseline=base)
                self.assertEqual("Combined vs base 90.00%" in log.getvalue(), comparable)
            for old, warn in ((.905, False), (.906, True)):
                with redirect_stdout(io.StringIO()) as log:
                    coverage.evaluate({"Combined": .90}, old)
                self.assertEqual("dropped" in log.getvalue(), warn)
            diff = root / "diff"
            diff.write_text("+++ b/internal/storage/a.go\n@@ -0,0 +3 @@\n+x\n")
            with redirect_stdout(io.StringIO()):
                self.assertEqual(coverage.report(root, diff=diff), 0)
                self.assertEqual(coverage.report(root, diff=diff, strict=True), 1)
                self.assertEqual(coverage.evaluate({"Combined": .85}, strict=True), 0)

    def test_benchmark_comparison(self):
        current = {"conditions": {"go": "a"}, "cases": {"ls/1": {"median_ms": 15}}}
        for platform, expected in (("a", "::warning::"), ("b", "N/A")):
            base = {"conditions": {"go": platform}, "cases": {"ls/1": {"median_ms": 10}}}
            with redirect_stdout(io.StringIO()) as log:
                benchmark.compare(current, base)
            self.assertIn(expected, log.getvalue())

    def test_skill_refs_and_evals(self):
        with tempfile.TemporaryDirectory() as tmp:
            skill = Path(tmp) / "demo"
            (skill / "evals").mkdir(parents=True)
            (skill / "SKILL.md").write_text("---\nname: demo\ndescription: demo\n---\n[guide](guide.md)")
            suite = {"skill_name": "demo", "dataset_version": "1.0.0", "evals": [
                {"id": "example", "prompt": "q", "assertions": ["a"]}]}
            target = skill / "evals/evals.json"
            target.write_text(json.dumps(suite))
            self.assertIn("guide.md", str(check_skills.inspect(skill)))
            (skill / "guide.md").touch()
            self.assertEqual(check_skills.inspect(skill), [])
            suite["evals"][0]["id"] = 1
            target.write_text(json.dumps(suite))
            self.assertTrue(check_skills.inspect(skill))

    def test_scanner_failure_is_redacted(self):
        for code in (0, 10, 1):
            result = subprocess.CompletedProcess([], code, b"synthetic-text", b"synthetic-text")
            with patch.object(subprocess, "run", return_value=result):
                if code:
                    with self.assertRaises(RuntimeError) as caught:
                        security.checked(["gitleaks"])
                    self.assertNotIn("synthetic-text", str(caught.exception))
                else:
                    self.assertEqual(security.checked(["gitleaks"]), result.stdout)
        with patch.object(subprocess, "run", side_effect=FileNotFoundError), \
                redirect_stderr(io.StringIO()) as log:
            self.assertEqual(security.main(), 1)
        self.assertIn("FAILED govulncheck", log.getvalue())

    def test_vulnerability_gate(self):
        config = b'{"config":{"scan_level":"symbol"}}'
        match = config + b'\n{"finding":{"osv":"TEST","trace":[{"package":"demo","function":"f"}]}}'
        with patch.object(security, "checked", return_value=config):
            security.vulnerabilities()
        with patch.object(subprocess, "run"), patch.object(security, "checked", side_effect=[match, b"", config]):
            with self.assertRaisesRegex(RuntimeError, "TEST"):
                security.vulnerabilities()
        with self.assertRaises(ValueError):
            security.findings(b"")
