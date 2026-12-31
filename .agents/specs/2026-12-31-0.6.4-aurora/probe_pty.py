"""python3 -B probe_pty.py /path/to/kubenav；只使用临时 HOME、PTY 和回环端口。"""
from contextlib import ExitStack
import fcntl
import json
import os
from pathlib import Path
import select
import signal
import socket
import subprocess
import sys
import tempfile
import termios


def interrupt(binary, index, shell):
    with ExitStack() as stack:
        home = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        env = dict(HOME=str(home), TMPDIR=str(home), TERM="xterm-256color", PATH="/usr/bin:/bin")
        settings = home / ".config/kswitch"
        settings.mkdir(parents=True, mode=0o700)
        (settings / "config.json").write_text('{"language":"en"}')

        def run(*args):
            result = subprocess.run([binary, *args], input=b"y\n", capture_output=True,
                                    cwd=home, env=env, timeout=10)
            assert result.returncode == 0, (args, result.stderr)
            return result.stdout

        listeners = {}
        for name in ("alpha", "beta", "gamma"):
            sock = stack.enter_context(socket.socket())
            sock.bind(("127.0.0.1", 0))
            listeners[name] = sock
            config = {
                "apiVersion": "v1", "kind": "Config", "current-context": name,
                "contexts": [{"name": name, "context": {"cluster": "c", "user": "u"}}],
                "clusters": [{"name": "c", "cluster": {"server": f"http://127.0.0.1:{sock.getsockname()[1]}"}}],
                "users": [{"name": "u", "user": {"token": "synthetic"}}],
            }
            (home / name).write_text(json.dumps(config))
            run("import", "--no-edit", name)

        def history():
            return {item["name"]: item["probe"]["time"] for item in json.loads(run("ls", "-o", "json"))}

        assert len(history()) == 3
        # ls 排序与探测顺序独立。按回环请求记录实际顺序，前几项断开连接，
        # 最后一项阻塞在等待响应阶段。
        for sock in listeners.values():
            sock.listen()
        names = []
        master, slave = os.openpty()
        stack.callback(os.close, master)
        termios.tcsetwinsize(slave, (24, 80))
        cmd = [binary, "probe", "--all", "--timeout", "10s"]
        if shell:
            cmd = ["/bin/zsh", "-dfc", 'trap : INT; "$@"; exit $?', "probe", *cmd]
        with subprocess.Popen(cmd, cwd=home, env=env, start_new_session=True,
                              preexec_fn=lambda: fcntl.ioctl(2, termios.TIOCSCTTY, 0),
                              stdout=slave, stderr=slave, stdin=subprocess.DEVNULL) as process:
            os.close(slave)
            try:
                for i in range(index + 1):
                    ready, _, _ = select.select(list(listeners.values()), [], [], 5)
                    assert len(ready) == 1, ready
                    target = ready[0]
                    names.append(next(name for name, sock in listeners.items() if sock == target))
                    # 单目标内的版本与身份请求并行，接收顺序不固定。
                    methods = set()
                    target.settimeout(3)
                    for _ in range(2):
                        connection = stack.enter_context(target.accept()[0])
                        connection.settimeout(3)
                        methods.add(connection.recv(4096).split()[0])
                        if i < index:
                            connection.close()
                    assert methods == {b"GET", b"POST"}, methods
                assert select.select([master], [], [], 2)[0]
                frame = os.read(master, 65536).decode()
                if shell:
                    # 只向子进程发信号，让 shell 独立计算退出状态。
                    child = subprocess.check_output(["pgrep", "-P", str(process.pid)])
                    os.kill(int(child), signal.SIGINT)
                else:
                    os.write(master, b"\x03")
                code = process.wait(timeout=5)
            finally:
                if process.poll() is None:
                    process.kill()
        assert code == (130 if shell else -signal.SIGINT), code
        assert f"{index}/3" in frame and names[index] in frame and "Ctrl-C" in frame, frame
        assert "Probe results" not in frame and frame.count("Ctrl-C") == index + 1, frame
        saved = [name for name, timestamp in history().items() if timestamp]
        assert sorted(saved) == sorted(names[:index]), saved
        print(f"PASS {names[index]} {index}/3 shell={shell} status={code} saved={saved}")


if __name__ == "__main__":
    for position in range(3):
        interrupt(Path(sys.argv[1]).resolve(), position, False)
    interrupt(Path(sys.argv[1]).resolve(), 1, True)
