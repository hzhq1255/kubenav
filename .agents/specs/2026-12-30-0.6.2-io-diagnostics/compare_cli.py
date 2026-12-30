"""仓库根运行 python3 .agents/specs/2026-12-30-0.6.2-io-diagnostics/compare_cli.py

--self-test 只检查旧版夹具。默认从工作树构建候选；--candidate PATH 可复用已构建的二进制。
"""

import argparse
import errno
import json
import os
from pathlib import Path
import shutil
import signal
import socket
import subprocess
import tempfile
import threading
import tty


TAG = "v0.6.1"
COMMANDS = "backup current edit import ls ns path probe repair restore rm run shell show tui use".split()
PROBE = "probe --all --timeout 100ms"
FORMATS = ("ls", "show demo", "current", PROBE)
LANGS = ("en", "zh-CN")
SECRET = b"SYNTHETIC_PRIVATE_MARKER"
IMPORT = "import --no-edit demo"


def check(ok, label):
    if not ok:
        raise AssertionError(label)


def build(root, output):
    subprocess.run(["go", "build", "-o", output, "./cmd/kubenav"], cwd=root, check=True)
    return output


def baseline(work):
    rev = subprocess.check_output(["git", "rev-parse", TAG + "^{commit}"]).decode().strip()
    check(rev == "a27577063d1e163d553fea0bace06ef36bf148b7", "unexpected baseline")
    src = work / "baseline"
    src.mkdir()
    archive = work / "src.tar"
    subprocess.run(["git", "archive", "-o", archive, rev], check=True)
    subprocess.run(["tar", "-xf", archive, "-C", src], check=True)
    return build(src, work / "old")


def drain(fd, data):
    # Linux PTY 最后一个从端关闭时返回 EIO；macOS 返回 EOF。
    try:
        while chunk := os.read(fd, 8192):
            data.extend(chunk)
    except OSError as exc:
        if exc.errno != errno.EIO:
            raise


class Comparison:
    def __init__(self, work, old, new, port):
        self.home = work / "home 测试"
        self.home.mkdir()
        self.snapshot = work / "saved"
        self.bins = old, new
        self.count = 0
        self.settings = self.home / ".config/kswitch/config.json"
        self.settings.parent.mkdir(parents=True, mode=0o700)
        self.source = {
            "apiVersion": "v1", "kind": "Config", "current-context": "demo",
            "contexts": [{"name": "demo", "context": {"cluster": "c", "user": "u"}}],
            "clusters": [{"name": "c", "cluster": {"server": f"http://127.0.0.1:{port}"}}],
            "users": [{"name": "u", "user": {"token": SECRET.decode()}}],
        }
        (self.home / "demo").write_text(json.dumps(self.source))

    def save(self):
        if self.snapshot.exists():
            shutil.rmtree(self.snapshot)
        shutil.copytree(self.home, self.snapshot, symlinks=True)

    def reset(self):
        shutil.rmtree(self.home)
        shutil.copytree(self.snapshot, self.home, symlinks=True)

    def run(self, binary, lang, args, data=b"", mode="pipe"):
        self.settings.write_text(json.dumps({"language": lang}))
        env = dict(HOME=str(self.home), PATH="/usr/bin:/bin", TMPDIR=str(self.home),
                   SHELL="/bin/sh", TERM="xterm", LC_ALL="C")
        streams = dict(stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        buf = bytearray()
        with tempfile.TemporaryFile(dir=self.home.parent) as stdin:
            stdin.write(data)
            stdin.seek(0)
            if mode == "tty":
                master, slave = os.openpty()
                tty.setraw(slave)
                streams["stdout"] = slave
                reader = threading.Thread(target=drain, args=(master, buf))
                reader.start()
            elif mode in ("stdout", "stderr"):
                read, write = os.pipe()
                os.close(read)
                streams[mode] = write
            try:
                proc = subprocess.run([binary, *args], cwd=self.home, env=env,
                                      stdin=stdin, timeout=15, **streams)
            finally:
                if mode == "tty":
                    os.close(slave)
                    reader.join()
                    os.close(master)
                elif mode in ("stdout", "stderr"):
                    os.close(write)
            out, err = proc.stdout or bytes(buf), proc.stderr or b""
            check(SECRET not in out + err, f"{args[0]}: marker leaked")
            return proc.returncode, out, err, stdin.read()

    def compare(self, cmd, code=0, *, machine=False, data=b"", mutate=False,
                langs=LANGS, modes=("pipe",), state=None):
        args = cmd.split() if isinstance(cmd, str) else cmd
        canonical = None
        results = {}
        for lang in langs:
            for mode in modes:
                label = f"{cmd} {lang} {mode}"
                for index, binary in enumerate(self.bins):
                    if mutate:
                        self.reset()
                    result = self.run(binary, lang, args, data, mode)
                    status, out, err, unread = result
                    check(status == code, f"{label} binary={index}: {status} != {code}")
                    if state:
                        state(label, out, err, unread)
                    if index == 0:
                        reference = result
                    else:
                        # 冻结方案允许修复的漏译；只接受这一格的精确前后值。
                        if (args == ["ls", "-o", "go-template"] and lang == "zh-CN"
                                and self.bins[0] != self.bins[1]):
                            old = b'kubenav: unsupported output format "go-template" (choose table, json or yaml)\n'
                            new = 'kubenav: 不支持输出格式 "go-template"（请选择 table、json 或 yaml）。\n'.encode()
                            check(reference[2] == old and err == new, label + ": translation")
                            reference = status, reference[1], new, reference[3]
                        for field, a, b in zip(("stdout", "stderr", "unread"),
                                               reference[1:], result[1:]):
                            check(a == b, f"{label}: {field} differs ({len(a)}/{len(b)})")
                    if machine:
                        if canonical is None:
                            canonical = out
                        check(out == canonical, f"{label}: language/TTY changed stdout")
                results[lang] = out
                self.count += 1
        if mutate:
            self.reset()
        return results

    def setup(self):
        self.save()
        self.compare("ls -o json", machine=True)
        for lang in LANGS:
            for answer in ("y", "是", ""):
                saved = answer == "y" or (answer == "是" and lang == "zh-CN")

                def committed(label, out, err, unread):
                    files = list(self.settings.parent.glob("configs/*.yaml"))
                    check(len(files) == int(saved), label + ": import state")

                self.compare(IMPORT, 0 if saved else 2, data=(answer + "\n").encode(),
                             mutate=True, langs=(lang,), state=committed)
        old = self.bins[0]
        check(self.run(old, "en", IMPORT.split(), b"y\n")[0] == 0, "seed")
        self.path = Path(json.loads(self.run(old, "en", ["ls", "-o", "json"])[1])[0]["configPath"])
        check(self.path.parent == self.settings.parent / "configs", "unexpected managed path")
        self.save()
        link = self.home / ".kube/config"

        def selected(label, out, err, unread):
            check(link.resolve() == self.path and self.path.stem.encode() in out, label)

        self.compare("use", 2, mutate=True)
        self.compare("use", data=b"1\nextra\n", mutate=True, state=selected)
        self.compare("use demo", -signal.SIGPIPE, modes=("stdout",), mutate=True)
        check(self.run(old, "en", ["use", "demo"])[0] == 0, "activate")
        self.save()

    def protocols(self):
        for cmd in ["", *COMMANDS]:
            help_text = self.compare((cmd + " --help").strip())
            check(all(help_text.values()), cmd + ": empty help")
            if cmd == "ls":
                check(len(set(help_text.values())) == 2, "language selection")
            if cmd:
                self.compare("__command_metadata flags " + cmd, machine=True)
        names = self.compare("__command_metadata commands", machine=True)
        check(names["en"].decode().splitlines() == COMMANDS, "command list")
        for cmd in ("__kn_env unset", "__kn_env select demo", "__complete", "path",
                    "current --prompt", *("current --get-" + field for field in
                    ("config-name", "context", "cluster", "user", "namespace"))):
            self.compare(cmd, machine=True, modes=("pipe", "tty"))
        self.compare("__kn_env help")
        rows = self.compare("ls --status 未探测 -o json")
        check(json.loads(rows["zh-CN"])[0]["id"] == self.path.stem, "status alias")

    def formats(self):
        for cmd in FORMATS:
            name = cmd.split()[0]
            probe = name == "probe"
            self.compare(name + " --schema", machine=True)
            self.compare(cmd, int(probe), mutate=probe)
            for fmt in ("json", "yaml"):
                outputs = []
                for opts in (["-o", fmt], ["--output", fmt], ["--output=" + fmt],
                             ["-o", " " + fmt.upper() + " "]):
                    result = self.compare(cmd.split() + opts, int(probe), machine=True,
                                          modes=("pipe", "tty"), mutate=probe)
                    outputs.append(result["en"])
                check(outputs[0] and len(set(outputs)) == 1, cmd + ": format aliases")
                if fmt == "json":
                    json.loads(outputs[0])
            for opts in (["--output="], ["-o", ""], ["--output", "table"],
                         ["--output", " "], ["--output= TABLE "],
                         ["-o", "go-template"], ["-o"], ["--output"]):
                valid = name == "ls" and opts[-1] in ("--output=", "", "table", " ", "--output= TABLE ")
                args = cmd.split() if valid else [name]

                def rejected(label, out, err, unread):
                    check(not out and err and unread == b"1\n", label + ": invalid format")

                self.compare(args + opts, int(not valid), data=b"1\n",
                             state=None if valid else rejected)

    def problems(self):
        original = self.path.read_bytes()
        for problem in ("invalid", "missing", "mode", "reference"):
            if problem == "invalid":
                self.path.write_bytes(b"token: [" + SECRET)
            elif problem == "missing":
                self.path.unlink()
            elif problem == "mode":
                self.path.chmod(0o644)
            else:
                ref = dict(self.source, users=[{"name": "u", "user": {"tokenFile": SECRET.decode()}}])
                self.path.write_text(json.dumps(ref))
            for cmd in ("ls", "show demo"):
                for fmt in ("json", "yaml"):
                    def fields(label, out, err, unread):
                        check(not err and b"configProblem" in out, problem + ": " + label)
                        if fmt == "json":
                            doc = json.loads(out)
                            row = doc[0] if cmd == "ls" else doc
                            check(row["configPath"] == str(self.path) and row["status"]
                                  and bool(row["configProblem"]) == (problem != "reference"),
                                  problem + ": " + label)

                    self.compare(cmd + " -o " + fmt, machine=True, state=fields,
                                 modes=("pipe", "tty"))
            self.reset()
            check(self.path.read_bytes() == original, "fixture restore")

    def pipes(self):
        for cmd in ("ls", "ls -o json", "show demo", "current --prompt",
                    "current --get-context", "path", "--help", PROBE + " -o json",
                    "ns team-a", "current --get-namespace"):
            self.compare(cmd, -signal.SIGPIPE, modes=("stdout",), mutate=True)
        for cmd in (IMPORT, "no-such-command"):
            self.compare(cmd, -signal.SIGPIPE, modes=("stderr",), mutate=True)
        self.compare("run demo -- /bin/sh -c true", modes=("stdout",))

    def child(self):
        script = self.home / "child"
        script.write_text("#!/bin/sh\nprintf 'out\\033\\001\\n'\nprintf 'err\\r\\n' >&2\nexit 37\n")
        script.chmod(0o700)

        def raw(label, out, err, unread):
            check(out == b"out\x1b\x01\n" and b"err\r\n" in err, label + ": child bytes")

        self.compare(["run", "demo", "--", str(script)], 37, state=raw)
        self.compare(["shell", "demo", "--shell", str(script)], 37, state=raw)

    def controls(self):
        value = "ctrl\n\x1b\u202e末"
        clean = "ctrl���末".encode()
        config = dict(self.source)
        config["current-context"] = value
        config["contexts"] = [dict(self.source["contexts"][0], name=value)]
        (self.home / "ctrl").write_text(json.dumps(config))
        old = self.bins[0]
        args = ["import", "--no-edit", "--name", value, "ctrl"]
        check(self.run(old, "en", args, b"y\n")[0] == 0, "control fixture")
        rows = json.loads(self.run(old, "en", ["ls", "-o", "json"])[1])
        ident = next(row["id"] for row in rows if row["name"] == value)
        check(self.run(old, "en", ["use", ident])[0] == 0, "control activation")
        for cmd in ("__complete", "current --prompt", "current --get-context",
                    "current --get-config-name"):
            out = self.compare(cmd, machine=True)["en"]
            check(clean in out.splitlines() and b"\x1b" not in out, cmd + ": controls")
        doc = self.compare("current -o json", machine=True)["en"]
        check(json.loads(doc)["effective"]["context"] == value, "raw context")
        self.compare("current -o yaml", machine=True)
        self.compare("show " + ident, state=lambda label, out, err, unread:
                     check(clean in out and b"\x1b" not in out + err, "unsafe detail"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--self-test", action="store_true")
    group.add_argument("--candidate", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp, socket.socket() as sock:
        # 占住端口但不监听，避免访问恰好存在的服务。探测后还原整库，不删改任何时间字段。
        sock.bind(("127.0.0.1", 0))
        work = Path(tmp).resolve()
        old = baseline(work)
        new = old if args.self_test else (args.candidate.resolve() if args.candidate
                                        else build(Path.cwd(), work / "new"))
        suite = Comparison(work, old, new, sock.getsockname()[1])
        for step in (suite.setup, suite.protocols, suite.formats, suite.problems,
                     suite.pipes, suite.child, suite.controls):
            before = suite.count
            step()
            print(step.__name__, suite.count - before, flush=True)
        print("SELF-TEST ONLY" if args.self_test else "v0.6.1 vs candidate", suite.count)


if __name__ == "__main__":
    main()
