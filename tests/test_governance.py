import runpy
import unittest
from contextlib import redirect_stdout
from io import StringIO
from pathlib import Path
from unittest.mock import patch


scope = runpy.run_path(str(Path(__file__).resolve().parents[1] /
                           ".agents/skills/architecture-governance/scripts/scope.py"))


class GovernanceScopeTest(unittest.TestCase):
    def test_production_only(self):
        diff = (b"10\t3\tinternal/commands/probe/probe.go\0"
                b"0\t2\tinternal/commands/probe/removed.go\0"
                b"4\t5\tkubenav.plugin.zsh\0"
                b"999\t0\tinternal/commands/probe/probe_test.go\0"
                b"999\t0\tinternal/testdata/example.go\0"
                b"999\t0\tdocs/modules/README.md\0")
        self.assertEqual(scope["measure"](diff), ({"internal/commands/probe"}, 3, 24))

    def test_each_limit_is_inclusive(self):
        check = scope["triggers"]
        self.assertFalse(check(range(4), 14, 999))
        for stats in [(range(5), 5, 5), (range(1), 15, 15), (range(1), 1, 1000)]:
            with self.subTest(stats=stats):
                self.assertEqual(len(check(*stats)), 1)

    def test_unmeasurable_production_file(self):
        with self.assertRaises(ValueError):
            scope["measure"](b"-\t-\tcmd/kubenav/main.go\0")

    def test_size_thresholds_are_independent(self):
        check = scope["size_hits"]
        for files, key in [
            ({"a.go": 500}, "pkg/a.go 行数"),
            ({f"{i}.go": 400 for i in range(5)}, "pkg 总行数"),
            ({f"{i}.go": 1 for i in range(15)}, "pkg 生产文件"),
        ]:
            with self.subTest(key=key):
                self.assertEqual(list(check({"pkg": files})), [key])
                name = next(iter(files))
                if files[name] == 1:
                    del files[name]
                else:
                    files[name] -= 1
                self.assertFalse(check({"pkg": files}))

    def test_small_change_checks_whole_package_at_both_commits(self):
        def git(*args):
            if args[0] == "rev-parse":
                return args[-1].split("^")[0].encode()
            if args[0] == "merge-base":
                return b""
            if args[0] == "diff":
                return b"1\t0\tinternal/a/x.go\0"
            if args[0] == "ls-tree":
                return b"internal/a/x.go\0internal/a/y.go\0internal/a/x_test.go\0internal/b/z.go\0"
            self.assertEqual(args[:2], ("cat-file", "blob"))
            ref, path = args[2].split(":")
            self.assertIn(path, {"internal/a/x.go", "internal/a/y.go"})
            lines = 1600 if path.endswith("y.go") else int(ref)
            return b"\n".join([b"// comment"] * lines)

        main = scope["main"]
        with patch.dict(main.__globals__, git=git):
            for old, new, expected in [(399, 400, 2), (400, 401, 0), (499, 500, 2)]:
                with self.subTest(old=old), redirect_stdout(StringIO()) as output:
                    self.assertEqual(main(["--from", str(old), "--head", str(new)]), expected)
                    self.assertIn("存量复核：internal/a/y.go", output.getvalue())
