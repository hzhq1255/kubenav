#!/usr/bin/env python3
"""V01 定向验收：python3 -B tests/ssh_loopback.py [--fixture-only]。

仅用已缓存的 x/crypto v0.58.0、系统 OpenSSH 客户端和 tmux；不修改根模块或 CI。
回环端只提供合成文件，真实 sshd、外部主机与终端恢复故障另行验收。
"""

import argparse
import base64
import os
import secrets
import shlex
import signal
import subprocess
import sys
import tempfile
import time
from contextlib import contextmanager
from pathlib import Path

sys.dont_write_bytecode = True
from e2e import Failure, ROOT, Sandbox, find_tool, prepare_binary, require, run_process
from e2e_scenarios import IMPORT, SECRET, fixture

ARGS = ("import", "--no-edit", "--ssh", "fixture", "--remote-path", "source/config")
PROMPT = "fixture@127.0.0.1's password:"
READS = ["directory", "config", "ca", "token"]


def build_server(s):
    go = find_tool("go")
    cache, modules = subprocess.check_output(
        [go, "env", "GOCACHE", "GOMODCACHE"], cwd=ROOT, text=True,
        env=dict(os.environ, GOENV="off", GOTOOLCHAIN="local", GOPROXY="off")).splitlines()
    env = dict(s.env, GOENV="off", GOTOOLCHAIN="local", GOWORK="off", GOPROXY="off",
               GOSUMDB="off", GOCACHE=cache, GOMODCACHE=modules, CGO_ENABLED="0")
    (s.root / "go.mod").write_text("module loopback\n\ngo 1.26.0\n\nrequire golang.org/x/crypto v0.58.0\n")
    result = run_process([go, "build", "-mod=mod", "-o", "server",
                          ROOT / "tests/testdata/ssh_loopback.go"], cwd=s.root, env=env, timeout=180)
    require(result.returncode == 0, "离线构建 SSH 夹具失败，请检查本机 Go 缓存")


def until(condition, message, seconds=5):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if condition():
            return
        time.sleep(0.05)
    raise Failure(message)


@contextmanager
def child(s, argv, **kwargs):
    with subprocess.Popen(argv, cwd=s.root, env=s.env, stderr=subprocess.DEVNULL, **kwargs) as proc:
        try:
            yield proc
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    proc.kill()


def install_client(s, port):
    ssh = find_tool("ssh")
    config = s.root / "client"
    config.write_text(f"""Host *
    HostName 127.0.0.1
    Port {port}
    User fixture
    UserKnownHostsFile "{s.root}/known"
    GlobalKnownHostsFile /dev/null
    StrictHostKeyChecking yes
    UpdateHostKeys no
    IdentityAgent none
    IdentitiesOnly yes
    IdentityFile "{s.root}/identity"
    PreferredAuthentications password
    NumberOfPasswordPrompts 1
    ControlPath none
    ControlMaster no
""")
    # 后续复用保留产品传入的 -F /dev/null，禁止回退到任何未隔离的网络路径。
    wrapper = s.bin_dir / "ssh"
    wrapper.write_text(f'''#!/bin/sh
cd {shlex.quote(str(s.root))} || exit 1
ssh={shlex.quote(ssh)}
case "$1" in
    -F)
        [ "$2" = /dev/null ] && [ "$3" = -S ] && [ "$5" = -oBatchMode=yes ] &&
            [ "$6" = -oProxyCommand=/usr/bin/false ] || exit 1
        case "$*" in
            *"cat < '/physical/config'"*)
                if [ -f cut ]; then
                    "$ssh" -F /dev/null -S "$4" -O exit fixture || exit 1
                    : > disconnected
                fi ;;
        esac
        exec "$ssh" "$@" ;;
    -M)
        [ "$2" = -N ] && [ "$3" = -T ] && [ "$4" = -S ] || exit 1
        echo "$$ $5" >> masters ;;
esac
exec "$ssh" -F ./client "$@"
''')
    wrapper.chmod(0o700)
    return ssh


def source(s, namespace):
    fixture(s.root / "config", "lab", namespace=namespace,
            cluster={"certificate-authority": "ca"}, auth={"tokenFile": "token"})
    (s.root / "ca").write_bytes(b"fixture-ca")
    (s.root / "token").write_text(SECRET)


def events(s):
    return (s.root / "events").read_text().splitlines()[1:]


def check_events(s, start, expected):
    until(lambda: len(events(s)[start:]) >= len(expected), "回环服务未收到预期事件")
    seen = events(s)[start:]
    require(seen == expected, f"回环事件 {seen}，预期 {expected}")
    s.note(f"检查通过：回环事件 {seen}")


@contextmanager
def check_fixture(s, ssh):
    # 独立免密连接贯穿整轮验证；其余测试不得借用或关闭该连接。
    control = [ssh, "-F", "./client", "-S", "user"]
    with child(s, [*control, "-oPreferredAuthentications=publickey", "-MN", "fixture"]):
        until(lambda: (s.root / "user").is_socket(), "合成密钥建连失败")
        check_events(s, 0, ["connect", "authenticated"])
        commands = [("cd -P './source/' && pwd -P", b"/physical\n")]
        commands.extend((f"cat < '/physical/{name}'", (s.root / name).read_bytes()) for name in READS[1:])
        for command, data in commands:
            result = run_process([ssh, "-F", "/dev/null", "-S", "user", "-oProxyCommand=/usr/bin/false",
                                  "fixture", command], env=s.env, cwd=s.root)
            require(result.returncode == 0 and result.stdout == data, "免密复用读取失败")
        check_events(s, 2, READS)
        yield
        result = run_process([*control, "-O", "check", "fixture"], env=s.env, cwd=s.root)
        s.check(result.returncode == 0, "原有用户控制连接仍可用")


def enter_password(s, password):
    # 从管道送入本用例独占的 tmux server，避免口令出现在进程参数或日志里。
    result = run_process([s.tmux, "-S", str(s.socket), "load-buffer", "-"],
                         cwd=s.root, env=s.env, stdin=password.encode())
    require(result.returncode == 0, "无法传递合成口令")
    s.mux("paste-buffer", "-d", "-t", "=main:0.0")
    s.keys("main", "Enter")


def run(options):
    with tempfile.TemporaryDirectory(dir=ROOT / "tests", prefix="v.") as directory:
        root = Path(directory)
        binary = Path(find_tool("ssh")) if options.fixture_only else prepare_binary(root, options.binary, {})
        s = Sandbox(root, sys.stdout, binary, None, find_tool("tmux"), find_tool("zsh"))
        (root / "tmp").mkdir()
        s.env["TMPDIR"] = str(root / "tmp")
        build_server(s)
        # 避免 OpenSSH 套接字路径超长；所有进程的工作目录均为本次临时目录。
        s.env["TMPDIR"] = "tmp"
        source(s, "first")
        password = secrets.token_hex(16)
        with (root / "events").open("ab") as log, child(
                s, [root / "server"], stdin=subprocess.PIPE, stdout=log) as server:
            server.stdin.write((password + "\n").encode())
            server.stdin.close()
            until(lambda: (root / "events").stat().st_size, "回环服务启动失败")
            ssh = install_client(s, int((root / "events").read_text()))
            with check_fixture(s, ssh):
                try:
                    s.shell()
                    start = len(events(s))
                    serial = s.start("ssh -S none fixture \"cd -P './source/' && pwd -P\"")
                    s.wait("main", PROMPT, command=serial)
                    enter_password(s, password)
                    s.finish(serial, expected=("/physical",), absent=(password,))
                    check_events(s, start, ["connect", "password", "authenticated", "directory", "closed"])
                    if not options.fixture_only:
                        exercise(s, password)
                finally:
                    s.cleanup()


def snapshot(s):
    return {p.relative_to(s.library): p.read_bytes() for p in s.library.rglob("*") if p.is_file()}


def check_closed(s, start, reads=READS, auth=True, password=True):
    expected = ["connect"] + ["password"] * password + ["authenticated"] * auth + reads + ["closed"]
    check_events(s, start, expected)
    pid, socket = (s.root / "masters").read_text().splitlines()[-1].split()
    try:
        os.kill(int(pid), 0)
    except ProcessLookupError:
        pass
    else:
        raise Failure("控制进程未回收")
    s.check(not (s.root / socket).parent.exists() and not list((s.root / "tmp").glob("kn-*")),
            "确认前或失败后控制目录和套接字已清理")


def saved(s, namespace, original=None):
    files = s.config_files()
    require(len(files) == 1, "应只有一个受管条目")
    entry, body = next(iter(files.items()))
    if original is not None:
        s.check(entry == original, "刷新保留条目 ID")
    s.check(namespace.encode() in body and SECRET.encode() in body and
            base64.b64encode(b"fixture-ca") in body and b"tokenFile:" not in body,
            f"受管配置包含命名空间 {namespace} 及两份内嵌引用")
    return entry


def cli(s, password, namespace, refresh=False):
    source(s, namespace)
    start = len(events(s))
    serial = s.start((*ARGS, "--refresh") if refresh else ARGS)
    s.wait("main", PROMPT, command=serial)
    enter_password(s, password)
    s.wait("main", IMPORT, command=serial)
    check_closed(s, start)
    s.input("main", "y")
    s.finish(serial, expected=("Saved 1 entries",), absent=(password, SECRET))


def failures(s, password):
    source(s, "unpublished")
    original = snapshot(s)
    known = s.root / "known"
    trusted = known.read_bytes()
    client = s.root / "client"
    config = client.read_text()
    args = (*ARGS, "--refresh")
    start = len(events(s))
    s.cli(*args, stdin=b"y\n", code=1, expected=("SSH read failed",), absent=(PROMPT, SECRET))
    check_events(s, start, ["connect", "closed"])
    s.check(snapshot(s) == original, "非 TTY 不等待口令且不写库")
    client.write_text(config.replace("PreferredAuthentications password", "PreferredAuthentications publickey"))
    start = len(events(s))
    s.command(args, code=2, replies=((IMPORT, "n"),), absent=(PROMPT, SECRET))
    check_closed(s, start, password=False)
    s.check(snapshot(s) == original, "免密刷新预览后取消不写库")
    client.write_text(config.replace("ControlPath none", "ControlPath user"))
    for mode in ("reject", "changed", "cancel", "cut", "stall"):
        s.note(f"SSH 失败路径：{mode}")
        if mode == "changed":
            known.write_bytes((s.root / "changed").read_bytes())
        if mode in ("cut", "stall"):
            (s.root / mode).touch()
        before = known.read_bytes()
        start = len(events(s))
        serial = s.start(args)
        if mode == "stall":
            until(lambda: f"__END_{serial}__=" in s.capture("main", True).partition(
                f"\n__BEGIN_{serial}__\n")[2], "握手超时后命令未退出", 16)
        elif mode != "changed":
            s.wait("main", PROMPT, command=serial)
            if mode == "cancel":
                s.keys("main", "C-c")
            else:
                enter_password(s, password if mode == "cut" else "wrong")
        s.finish(serial, code=2 if mode == "cancel" else 1, absent=(IMPORT, password, SECRET))
        check_closed(s, start, ["directory"] if mode == "cut" else [], mode == "cut",
                     mode in ("reject", "cut"))
        if mode == "cut":
            s.check((s.root / "disconnected").exists(), "目录解析后切断控制连接，主文件未回退直连")
        s.check(known.read_bytes() == before and snapshot(s) == original, "信任文件与原库字节不变")
        s.command('[[ "$(stty -g)" == "$saved_tty" ]]')
        known.write_bytes(trusted)
        if mode in ("cut", "stall"):
            (s.root / mode).unlink()


def tui(s, password):
    s.command('export KUBENAV_HOME="$PWD/tui-library"')
    s.library = s.root / "tui-library"
    prompts = s.capture("main", history=True).count(PROMPT)
    serial = s.start(("tui",))
    s.wait("main", "The library is empty", screen=True)
    s.keys("main", "a")
    s.wait("main", "Import source", "SSH host", screen=True)
    s.keys("main", "Down", "Down", "Enter")
    s.wait("main", "SSH alias", screen=True)
    s.input("main", "fixture")
    s.wait("main", "Remote kubeconfig path", screen=True)
    entry = None
    for namespace in ("third", "cancelled", "fourth"):
        source(s, namespace)
        start = len(events(s))
        if entry is None:
            s.input("main", "source/config")
        else:
            s.keys("main", "R")
        # 暂停全屏会露出上一次的口令提示；必须等待新增的一条，避免把口令发到回显中的终端。
        prompts += 1
        until(lambda: s.capture("main", history=True).count(PROMPT) == prompts, "未出现新的 SSH 口令提示")
        if namespace == "cancelled":
            original = snapshot(s)
            s.keys("main", "C-c")
            s.wait("main", "Cancelled.", "1/1 contexts", screen=True)
            check_closed(s, start, [], auth=False, password=False)
            s.check(snapshot(s) == original, "TUI 中断认证后返回原列表且不写库")
            continue
        enter_password(s, password)
        if entry is None:
            s.wait("main", "Management info", "Context: lab", screen=True)
            s.keys("main", "Tab", "Tab", "Tab", "Tab", "Enter")
        s.wait("main", "Import preview" if entry is None else "Refresh preview", "> Cancel", screen=True)
        check_closed(s, start)
        s.keys("main", "Down", "Enter")
        s.wait("main", "Saved 1 entries", "1/1 contexts", screen=True)
        entry = saved(s, namespace, entry)
    s.keys("main", "q")
    s.finish(serial, absent=(password, SECRET))


def exercise(s, password):
    known = (s.root / "known").read_bytes()
    s.command("saved_tty=$(stty -g)")
    cli(s, password, "first")
    entry = saved(s, "first")
    cli(s, password, "second", refresh=True)
    saved(s, "second", entry)
    failures(s, password)
    tui(s, password)
    s.check((s.root / "known").read_bytes() == known, "原始信任文件未改变")
    s.command('[[ "$(stty -g)" == "$saved_tty" ]]')
    s.check(all(password.encode() not in path.read_bytes() for path in s.root.rglob("*")
                if path.is_file() and not path.is_symlink()), "测试目录未持久化 SSH 口令")


if __name__ == "__main__":
    os.umask(0o077)

    def interrupt(_signum, _frame):
        raise KeyboardInterrupt

    signal.signal(signal.SIGTERM, interrupt)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixture-only", action="store_true")
    parser.add_argument("--binary", type=Path, help="指定本地绝对路径的待验收二进制")
    try:
        run(parser.parse_args())
    except Failure as error:
        sys.exit(str(error))
