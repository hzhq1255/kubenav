import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).resolve().parents[1] / "scripts" / "check_suite.py"


def valid_suite() -> dict:
    return {
        "skill_name": "demo",
        "dataset_version": "1.0.0",
        "evals": [
            {
                "id": "help",
                "prompt": "改帮助文案",
                "expected_output": "帮助包含新文案",
                "files": [],
                "assertions": ["帮助输出包含新文案"],
            }
        ],
    }


class CheckSuiteTest(unittest.TestCase):
    def run_check(self, root: Path) -> subprocess.CompletedProcess:
        return subprocess.run([sys.executable, str(SCRIPT), str(root)],
                              capture_output=True, text=True)

    def make_skill(self, suite, checks=None) -> Path:
        directory = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: __import__("shutil").rmtree(directory, ignore_errors=True))
        (directory / "evals").mkdir()
        (directory / "evals" / "evals.json").write_text(json.dumps(suite), encoding="utf-8")
        if checks is not None:
            (directory / "evals" / "checks.json").write_text(json.dumps(checks), encoding="utf-8")
        return directory

    def test_valid_suite_and_checks(self):
        checks = {"checks": [{"eval": "help", "rule": "text_regex", "pattern": "新文案"}]}
        result = self.run_check(self.make_skill(valid_suite(), checks))
        self.assertEqual(result.returncode, 0, result.stdout)
        self.assertIn("OK", result.stdout)

    def test_duplicate_id_fails(self):
        suite = valid_suite()
        suite["evals"].append(dict(suite["evals"][0]))
        result = self.run_check(self.make_skill(suite))
        self.assertEqual(result.returncode, 1)
        self.assertIn("id 重复", result.stdout)

    def test_missing_assertions_fails(self):
        suite = valid_suite()
        suite["evals"][0]["assertions"] = []
        result = self.run_check(self.make_skill(suite))
        self.assertEqual(result.returncode, 1)
        self.assertIn("assertions", result.stdout)

    def test_unknown_rule_fails(self):
        checks = {"checks": [{"eval": "help", "rule": "magic_rule"}]}
        result = self.run_check(self.make_skill(valid_suite(), checks))
        self.assertEqual(result.returncode, 1)
        self.assertIn("未知 rule", result.stdout)

    def test_rule_missing_argument_fails(self):
        checks = {"checks": [{"eval": "help", "rule": "file_regex", "path": "a.py"}]}
        result = self.run_check(self.make_skill(valid_suite(), checks))
        self.assertEqual(result.returncode, 1)
        self.assertIn("缺少参数 pattern", result.stdout)

    def test_manifest_requires_model_and_time(self):
        directory = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: __import__("shutil").rmtree(directory, ignore_errors=True))
        (directory / "manifest.json").write_text(json.dumps({"skill": "demo"}), encoding="utf-8")
        result = self.run_check(directory)
        self.assertEqual(result.returncode, 1)
        self.assertIn("缺少字段 skill_version", result.stdout)
        self.assertIn("model", result.stdout)

    def test_valid_manifest(self):
        directory = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: __import__("shutil").rmtree(directory, ignore_errors=True))
        manifest = {
            "skill": "demo",
            "skill_version": "1.0.0",
            "dataset_version": "1.0.0",
            "model": {"provider": "zai-coding-plan", "model": "glm-5.3-flash", "variant": "low"},
            "git_head": "abc1234",
            "dirty": False,
            "started_at": "2026-12-07T10:00:00+08:00",
        }
        (directory / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
        result = self.run_check(directory)
        self.assertEqual(result.returncode, 0, result.stdout)


if __name__ == "__main__":
    unittest.main()
