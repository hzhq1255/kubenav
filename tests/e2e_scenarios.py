"""场景只用合成配置；实际输出留在内存，归档仅记录已验证的文字。"""

import base64
import json
import os
import re
import shlex
import shutil
import ssl
import stat
import subprocess
import sys
import threading
import time
from collections import Counter
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SCENARIOS = {}
PLUGIN = Path(__file__).resolve().parent.parent / "kubenav.plugin.zsh"
IMPORT = "Write the previewed changes?"
SECRET = "e2e-synthetic-credential"
REVIEW_PATH = "/apis/authentication.k8s.io/v1/selfsubjectreviews"
REVIEW_BETA_PATH = "/apis/authentication.k8s.io/v1beta1/selfsubjectreviews"
REVIEW_ALPHA_PATH = "/apis/authentication.k8s.io/v1alpha1/selfsubjectreviews"
REVIEW = {"apiVersion": "authentication.k8s.io/v1", "kind": "SelfSubjectReview"}


def scenario(function):
    SCENARIOS[function.__name__.replace("_", "-")] = function
    return function


def fixture(path, *contexts, namespace="lab", server=None, cluster=None, auth=None):
    server = server or f"https://{path.stem.replace(' ', '-')}.example.invalid"
    user = "fixture-user" if auth != {} else ""
    data = {
        "apiVersion": "v1", "kind": "Config", "current-context": contexts[0],
        "clusters": [{"name": "fixture-cluster", "cluster": {"server": server, **(cluster or {})}}],
        "users": [{"name": user, "user": {"token": SECRET} if auth is None else auth}] if user else [],
        "contexts": [{"name": name, "context": {"cluster": "fixture-cluster", "namespace": namespace,
                                               **({"user": user} if user else {})}}
                     for name in contexts],
    }
    path.write_text(json.dumps(data) + "\n", encoding="utf-8")
    return path


def import_file(s, path, *flags, binary=None):
    s.cli("import", "--no-edit", *flags, path, stdin=b"y\n", binary=binary, expected=("Saved",),
          absent=(SECRET,))


def script_entries(s, env=None):
    """机器协议：__complete 输出成对的 ID/名称，供脚本定位条目，顺序即库内顺序。"""
    output = s.cli("__complete", env=env, absent=(SECRET,)).stdout.decode()
    lines = output.splitlines()
    s.check(len(lines) % 2 == 0, "条目补全输出成对的 ID 与名称")
    return list(zip(lines[0::2], lines[1::2]))  # [(id, name), ...]


def entry_id(s, name, env=None):
    matches = [entry for entry, label in script_entries(s, env) if label == name]
    s.check(len(matches) == 1, f"机器协议恰好查到一条 {name}（实际 {len(matches)} 条）")
    found = matches[0]
    s.check(re.fullmatch(r"[0-9a-f]{32}", found) is not None, "ID 为 32 位十六进制")
    s.check(found in s.cli("show", name, env=env, absent=(SECRET,)).stdout.decode(),
            "人读详情也展示同一 ID，便于复制")
    return found


def managed(s, entry):
    return s.library / "configs" / f"{entry}.yaml"


def plain(result, expected, s, description):
    s.check(result.stdout == expected and result.stderr == b"", description)


@scenario
def rejected_imports(s):
    # 每个输入都通过正常 CLI 读取边界，确认即使预先输入 y 也不会发布无效条目。
    source = s.root / "input.yaml"
    for cluster, auth in (
        ({"server": "https://user:secret@example.invalid"}, None),
        ({"certificate-authority": "missing", "insecure-skip-tls-verify": True}, None),
        ({"certificate-authority": "missing", "certificate-authority-data": "YWJj"}, None),
        ({}, {"client-certificate": "missing"}),
        ({}, {"client-key": "missing"}),
        ({}, {"client-key-data": "YWJj"}),
        ({}, {"exec": {"apiVersion": "client.authentication.k8s.io/v1", "command": ""}}),
    ):
        fixture(source, "broken", cluster=cluster, auth=auth)
        s.cli("import", "--no-edit", source, stdin=b"y\n", code=1, absent=(SECRET, "user:secret"))
    fixture(source, "first", "second")
    raw = json.loads(source.read_bytes())
    raw["contexts"][1]["context"]["user"] = "absent"
    source.write_text(json.dumps(raw), encoding="utf-8")
    for answer, code in ((b"0\n", 1), (b"q\n", 2), (b"2\n", 1)):
        s.cli("import", "--no-edit", source, stdin=answer, code=code, absent=(SECRET,))
    s.check(not s.config_files(), "非法 TLS、凭据、认证和选择输入均不写入")
    s.cli("import", "--no-edit", source, stdin=b"all\ny\n", expected=("1 not written",), absent=(SECRET,))
    s.check(len(s.config_files()) == 1, "部分导入只提交有效 context")


@scenario
def session_failures(s):
    for args in (("probe", "--all"), ("probe", "missing"), ("probe", "--timeout", "0s"),
                 ("probe",), ("current", "-o", "json"), ("current", "-o", "invalid"),
                 ("current", "--prompt", "--get-context"), ("ns", "one", "two"),
                 ("restore", "missing", "--to", "/"), ("backup", "one", "two")):
        s.cli(*args, code=1, absent=(SECRET,))
    for args in (("path", "unknown"), ("current", "--get-context"), ("use", "missing"),
                 ("restore",), ("backup",), ("edit", "missing"), ("rm", "missing")):
        result = s.cli(*args, code=1)
        s.check(not result.stdout and result.stderr, "无效查询不在 stdout 混入诊断")
    for answer, status in ((b"q\n", 2), (b"bad\n", 1), (b"local\n\n", 2),
                           (b"ssh\nfixture\n/cancel\n", 2), (b"legacy\n", 1)):
        s.cli("import", stdin=answer, code=status)
    s.check(not s.config_files(), "取消或来源不可用时没有导入")
    source = fixture(s.root / "dev.yaml", "dev")
    import_file(s, source)
    import_file(s, fixture(s.root / "prod.yaml", "prod"))
    s.cli("use", "prod")
    original = s.default.readlink()
    s.cli("use", "prod")
    s.check(s.default.readlink() == original, "重复切换到当前默认项保留链接目标")
    dev = entry_id(s, "dev")
    before = s.config_files()
    for args in (("import", "--legacy", source), ("import", "--context", "dev", "--all-contexts", source),
                 ("import", "--ssh", "fixture", "--remote-path", "~someone/other"),
                 ("import", "--ssh", "fixture", "--remote-path", "/"),
                 ("import", "--ssh", "-invalid"), ("import", s.root / "missing.yaml"),
                 ("restore", s.root / "missing.tgz")):
        s.cli(*args, code=1, absent=(SECRET,))
    s.cli("import", "--ssh", "fixture", env={"PATH": str(s.bin_dir)}, code=1,
          expected=("OpenSSH client executable not found",))
    s.cli("run", "dev", "--", "kubenav", "current", expected=("dev",), absent=(SECRET,))
    s.cli("shell", "dev", env={"SHELL": ""}, stdin=b"exit 0\n", absent=(SECRET,))
    s.cli("run", "dev", "--", "sh", "-ec", '''
        export KUBECONFIG=prod.yaml
        test "$(kubenav current --get-context)" = prod
        if kubenav use dev; then exit 1; fi
    ''', absent=(SECRET,))
    s.cli("run", "dev", "--", "sh", "-ec", '''
        kubenav use prod
        kubenav ns local
        test "$(kubenav current --get-namespace)" = local
        if kubenav shell dev; then exit 1; fi
        unset KUBENAV_SESSION
        if kubenav use dev || kubenav ns danger; then exit 1; fi
    ''', absent=(SECRET,))
    s.cli("run", "dev", "--", "true", env={"TMPDIR": str(s.root / "bad:path")}, code=1)
    for flag in ("--prompt", "--get-context"):
        s.cli("current", flag, env={"KUBECONFIG": str(s.root / "absent")}, code=1)
    for args in (("run", "dev", "-n", "Bad_NS", "--", "touch", "started"),
                 ("run", "dev", "--", "./missing"), ("shell", "dev", "--shell", ""),
                 ("shell", "prod", "dev"), ("shell", "missing"), ("path", "dev", "prod")):
        s.cli(*args, code=1, absent=(SECRET,))
    s.check(not (s.root / "started").exists() and not list(s.root.glob("kubenav-*/config")),
            "参数错误及启动失败均不留下凭据")
    s.cli("shell", "--shell", "/bin/sh", stdin=b"1\nexit 37\n", code=37)
    for target in ("dev", dev):
        s.cli("run", "--", target, "--", "touch", "started", code=1)
    s.check(not (s.root / "started").exists(), "普通目标不能用双分隔符启动子进程")
    plain(s.cli("run", dev, "--", "printf", "%s", "-n"), b"-n", s, "分隔符后原样透传")
    s.cli("run", "dev", "--", "sh", "-c", "kill -TERM $$", code=143)
    s.cli("run", "dev", "--", "sh", "-ec", '''
        printf 'bad: [' > "$KUBECONFIG"
        if kubenav use prod || kubenav ns other; then exit 1; fi
        test "$(cat "$KUBECONFIG")" = 'bad: ['
    ''', absent=(SECRET,))
    s.check(s.config_files() == before and not list(s.root.glob("kubenav-*/config")),
            "损坏副本禁止切换，子进程结束后仍回收")
    for status in (0, 37):
        result = s.cli("run", "dev", "--", "sh", "-ec", '''
            printf '%s' "$KUBECONFIG"
            printf 'foreign' > replacement
            mv replacement "$KUBECONFIG"
            exit "$1"
        ''', "sh", str(status), code=status or 1, absent=(SECRET,))
        foreign = Path(result.stdout.decode())
        s.check(foreign.parent.parent == s.root and foreign.read_bytes() == b"foreign" and
                bool(result.stderr), "清理失败保留替换文件、报告诊断并保留非零退出码")
        foreign.unlink()
    s.cli("run", "dev", "--", "sh", "-ec", '''
        printf 'n\\n' | kubenav rm dev || test $? = 2
        kubenav current --get-config-name | grep -qx dev
        printf 'y\\n' | kubenav rm dev
        printf 'y\\n' | kubenav import --no-edit dev.yaml
        kubenav ns retained
        kubenav current -o json > detached.json
    ''', expected=("Active sessions",), absent=(SECRET,))
    detached = json.loads((s.root / "detached.json").read_bytes())
    s.check(detached["entry"] is None and detached["scope"] == "run" and
            detached["effective"]["namespace"] == "retained" and entry_id(s, "dev") != dev,
            "删除后副本仍可用，重建同名来源不重新关联")
    path = managed(s, entry_id(s, "dev"))
    for broken in (None, b"invalid: ["):
        if broken is None:
            path.unlink()
        else:
            path.write_bytes(broken)
            path.chmod(0o600)
        plain(s.cli("path", "dev"), os.fsencode(path) + b"\n", s, "路径查询不依赖凭据内容")
        item = json.loads(s.cli("show", "dev", "-o", "json", absent=(SECRET,)).stdout)
        s.check(bool(item["configProblem"]), "损坏或缺失的文件仍可查询管理信息")
        s.cli("run", "dev", "--", "touch", "started", code=1)
        s.cli("backup", s.root / "bad.tgz", code=1)
    s.check(not (s.root / "started").exists() and not (s.root / "bad.tgz").exists()
            and s.default.readlink() == original, "拒绝损坏来源，未启动子进程、发布备份或切换全局")


@scenario
def cli_lifecycle(s):
    pane = s.shell()
    src = fixture(s.root / "origin.yaml", "shared")
    copy = src.read_bytes()
    other = fixture(s.root / "other.yaml", "shared")
    s.command(("import", "--help"), expected=("--legacy", "--context", "--all-contexts", "--refresh"))
    folder = s.root / "本地 配置" / "team one"
    folder.mkdir(parents=True)
    (folder.parent / "team two").mkdir()
    target = fixture(folder / "demo file.yaml", "preview-only")
    original = target.read_bytes()
    for key in ("Escape", "C-c"):
        # 在 zsh 重新显示提示符前核对终端状态，避免行编辑器代为恢复。
        cancel = s.start('saved_tty=$(stty -g); kubenav import; result=$?; '
                         '[[ "$(stty -g)" == "$saved_tty" ]] && (exit "$result")')
        s.wait(pane, "config-* files", command=cancel)
        s.input(pane, "1")
        s.wait(pane, "Local kubeconfig path", command=cancel)
        s.text(pane, "本")
        s.keys(pane, "Tab")
        s.wait(pane, "本地 配置/", command=cancel)
        s.keys(pane, key)
        s.finish(cancel, code=2, absent=(SECRET,))
    # 路径结束后已到达的拒绝答复不能丢掉首字节，变成单独的 y。
    reject = s.start(("import", "--no-edit"))
    s.wait(pane, "config-* files", command=reject)
    s.input(pane, "1")
    s.wait(pane, "Local kubeconfig path", command=reject)
    s.text(pane, "origin.yaml\rny")
    s.wait(pane, IMPORT, command=reject)
    s.keys(pane, "Enter")
    s.finish(reject, code=2, absent=("Saved 1 entries.", SECRET))
    s.check(not script_entries(s) and not s.config_files(), "路径编辑结束时不吞下一提示的首字节")
    serial = s.start(("import", "--no-edit"))
    s.wait(pane, "config-* files", command=serial)
    s.input(pane, "1")
    s.wait(pane, "Local kubeconfig path", command=serial)
    # 同一段带标记粘贴中的第二行不能成为后续预览的确认输入。
    s.text(pane, "\x1b[200~origin.yaml\ny\n\x1b[201~")
    for prefix, completed in (("本", "本地 配置/"), ("te", "team two/"), ("o", "本地 配置/team one/"),
                              ("dem", "demo file.yaml")):
        s.text(pane, prefix)
        s.keys(pane, "Tab")
        s.wait(pane, completed, command=serial)
    s.keys(pane, "Enter")
    s.wait(pane, "preview-only", IMPORT, command=serial)
    s.keys(pane, "Enter")
    s.finish(serial, code=2, absent=(SECRET, "Saved 1 entries."))
    s.check(not script_entries(s) and not s.config_files() and target.read_bytes() == original,
            "CLI 连续补全中文、空格和多级路径后取消，不写入条目或改动源文件")
    s.command(("import",), replies=(("config-* files", "1"), ("Local kubeconfig path", str(src)),
                                    ("Name [origin]:", "Lab"), ("Group [—]:", "West"),
                                    ("Tags (comma-separated) [—]:", "blue,offline"),
                                    ("Description [—]:", "initial note"), (IMPORT, "y")),
              expected=("Saved 1 entries.",), absent=(SECRET,))
    import_file(s, other, "--name", "Other")
    s.check(src.read_bytes() == copy and not s.default.exists(), "导入不改源文件或全局入口")
    lab, other_id = entry_id(s, "Lab"), entry_id(s, "Other")
    s.check(lab != other_id, "同名 context/user 来自不同来源，有不同 ID")
    initial = s.config_files()
    s.command(("ls", "--group", "West", "--status", "not probed", "blue"),
              expected=("Lab",), absent=("Other",))
    s.command(("show", lab), expected=("initial note", "shared", "fixture-user"), absent=(SECRET,))
    s.command(("edit", lab), replies=(("Name [Lab]:", "Renamed"), ("Group [West]:", "Platform"),
                                      ("Tags (comma-separated) [blue,offline]:", "east,verified"),
                                      ("Description [initial note]:", "edited note"),
                                      ("Save this entry's management info?", "y")))
    s.command(("show", lab), expected=("Renamed", "Platform", "east, verified", "edited note"))
    s.check(s.config_files() == initial, "编辑只改元数据，不写受管 YAML")
    s.default.write_bytes(copy)
    s.command(("use", lab), code=1)
    s.check(not s.default.is_symlink() and s.default.read_bytes() == copy,
            "拒绝覆盖普通全局入口，内容未改")
    s.default.rename(s.default.with_suffix(".preserved"))
    s.command(("use", lab), expected=("Switched global default:", "Renamed", lab))
    s.check(s.default.readlink() == managed(s, lab), "全局软链指向指定受管 YAML")
    s.command(("rm", lab), code=1, expected=("global default; switch it before deleting",))
    s.check(s.default.readlink() == managed(s, lab) and s.config_files() == initial,
            "全局引用拒绝保留入口和条目")
    s.command(("use","Other"), expected=("Switched global default:", "Other", other_id))
    s.command(f"KUBECONFIG={shlex.quote(str(managed(s, lab)))} kubenav rm {lab}",
              code=2, expected=("Referenced by this session's KUBECONFIG", str(managed(s, lab))),
              replies=(("Delete this entry and its credential file?", "n"),))
    s.check(s.config_files() == initial, "取消删除不改变文件")
    s.command(("rm", lab), replies=(("Delete this entry and its credential file?", "y"),))
    s.cli("show", lab, code=1)
    s.check(s.config_files() == {f"{other_id}.yaml": initial[f"{other_id}.yaml"]},
            "删除仅移除指定条目及其配置")
    s.check(s.default.readlink() == managed(s, other_id), "保留另一条目的全局引用")


@scenario
def local_multi_legacy_refresh(s):
    s.shell()
    token = s.root / "token.txt"
    token.write_text(SECRET + "\n", encoding="utf-8")
    src = fixture(s.root / "multi.yaml", "blue", "green", auth={"tokenFile": "token.txt"})
    original_src = src.read_bytes()
    legacy = fixture(s.default.parent / "config-old", "old")
    original_legacy = legacy.read_bytes()
    s.default.symlink_to(legacy.name)
    output = s.command(("import", "--context", "blue", "--no-edit", src), code=2,
                       replies=((IMPORT, "n"),), expected=("add:",),
                       absent=(SECRET,))
    s.check(re.search(r"(?m)^\s*Context:\s+blue$", output) is not None and
            re.search(r"(?m)^\s*Context:\s+green$", output) is None, "仅预览选中的 blue context")
    s.check(not s.config_files(), "取消单 context 导入未写受管文件")
    s.command(("import", "--all-contexts", "--no-edit", "--group", "Team", "--tags", "lab",
               "--description", "keep me", src),
              replies=((IMPORT, "y"),), expected=("Saved 2 entries.",))
    one, two = entry_id(s, "multi/blue"), entry_id(s, "multi/green")
    files = s.config_files()
    s.check(len(files) == 2 and one != two, "多 context 各有独立 ID 和 YAML")
    for entry, context, other in ((one, "blue", "green"), (two, "green", "blue")):
        path = managed(s, entry)
        body = files[path.name]
        s.check(stat.S_IMODE(path.stat().st_mode) == 0o600 and
                f"current-context: {context}".encode() in body and
                f"name: {other}".encode() not in body and
                SECRET.encode() in body and b"tokenFile:" not in body,
                "受管 YAML 为 0600、只含所选 context，并内嵌相对引用凭据")
    s.check(SECRET.encode() not in (s.library / "kswitch.db").read_bytes(),
            "SQLite 不存合成凭据正文")
    s.check(src.read_bytes() == original_src, "多 context 导入不修改源文件")
    s.command(("import", "--no-edit", "--context", "blue", "--context", "green", src),
              expected=("No changes to write.",))
    s.check(s.config_files() == files, "重复导入不新增或改写文件")
    s.command(("import", "--legacy", "--no-edit"), replies=((IMPORT, "y"),),
              expected=("Saved 1 entries.",))
    s.check(legacy.read_bytes() == original_legacy and s.default.readlink() == Path(legacy.name),
            "旧 config-* 与原相对软链原样保留")
    token.write_text(SECRET + "-rotated\n", encoding="utf-8")
    fixture(src, "blue", "green", namespace="rotated", auth={"tokenFile": token.name})
    args = ("import", "--refresh", "--no-edit", "--context", "blue", src)
    preview = s.command(args, code=2, replies=((IMPORT, "n"),), absent=(SECRET,))
    text = " ".join(preview.split())
    s.check(all(value in text for value in (
        "Refresh preview", one, "Namespace before: lab", "Namespace after: rotated",
        "Global default: Does not reference this file", "Existing shell and run copies stay unchanged.",
        "Refreshing clears the previous probe result.",
    )), "刷新预览显示目标、命名空间前后值、默认引用、独立副本与历史影响")
    s.check(s.config_files()[f"{one}.yaml"] == files[f"{one}.yaml"], "取消刷新保留原 YAML")
    s.command(args, replies=((IMPORT, "y"),), expected=("Saved 1 entries.",))
    s.check(entry_id(s, "multi/blue") == one and b"namespace: rotated" in
            managed(s, one).read_bytes() and managed(s, two).read_bytes() == files[f"{two}.yaml"],
            "仅选定 context 原位刷新且保留 ID")
    s.cli("show", one, expected=("Team", "lab", "keep me", "rotated"))
    stable = s.config_files()
    token.rename(token.with_suffix(".missing"))
    s.command(args, code=1)
    s.check(s.config_files() == stable and s.default.readlink() == Path(legacy.name),
            "来源引用失效的刷新失败，库与原入口均不变")
    s.cli("path", one)

    def details():
        return json.loads(s.cli("show", one, "-o", "json", absent=(SECRET,)).stdout)

    before = details()
    path = managed(s, one)
    damaged = f"token: {SECRET}-damaged\r\ncontexts: [".encode()
    path.write_bytes(damaged)
    s.check(bool(details()["configProblem"]), "修复前可按原 ID 查到损坏条目")
    candidate = fixture(s.root / "trusted.yaml", "blue", namespace="recovered",
                        auth={"token": SECRET + "-replacement"})
    wrong = fixture(s.root / "wrong.yaml", "green")
    backups = s.library / "backups"
    preview = ("Repair preview", "Invalid kubeconfig", "trusted.example.invalid",
               "recovered", "Original rescue path", "Replace the damaged config?")
    for source, answer, code, expected in (
            (candidate, b"n\n", 2, preview), (wrong, b"y\n", 1, ("cannot preview repair",))):
        s.cli("repair", one, "--from", source, stdin=answer, code=code, expected=expected,
              absent=(SECRET, "Repaired entry"))
        s.check(path.read_bytes() == damaged and not any(backups.glob("repair-*.yaml"))
                and s.default.readlink() == Path(legacy.name),
                "取消或候选 context 不符时原件字节和默认软链不变，不创建救援副本")

    s.cli("repair", one, "--from", candidate, stdin=b"y\n",
          expected=(*preview, "Repaired entry"), absent=(SECRET,))
    copies = list(backups.glob("repair-*.yaml"))
    s.check(len(copies) == 1 and stat.S_ISREG(copies[0].lstat().st_mode)
            and stat.S_IMODE(copies[0].stat().st_mode) == 0o600 and copies[0].read_bytes() == damaged,
            "唯一救援副本为 0600 普通文件，逐字节保留损坏原件")
    after = details()
    preserved = ("id", "name", "group", "tags", "description", "context", "source", "configPath")
    s.check(all(after[key] == before[key] for key in preserved) and after["id"] == one
            and after["configProblem"] == "" and after["namespace"] == "recovered"
            and (SECRET + "-replacement").encode() in path.read_bytes()
            and managed(s, two).read_bytes() == stable[f"{two}.yaml"]
            and s.default.readlink() == Path(legacy.name),
            "原位修复保留 ID、管理信息与来源，使用候选凭据，不影响另一条目或默认软链")
    plain(s.cli("run", one, "--", "kubenav", "current", "--get-namespace", absent=(SECRET,)),
          b"recovered\n", s, "子进程可读取修复后的命名空间")


def prepare_child_prompt(s):
    # 子 Shell 也要隔离宿主启动文件，避免 Ubuntu 全局 compinit 在提示符之前请求确认。
    (s.home / ".zshenv").write_text("unsetopt GLOBAL_RCS\n", encoding="utf-8")
    # 外层测试 zsh 用 -f 跳过启动文件。只有实际进入交互子 Shell 后才显示此提示符。
    (s.home / ".zshrc").write_text(
        '[[ -n $KUBENAV_SESSION && -f $KUBECONFIG ]] && PS1="__KN_CHILD_READY__ "\n',
        encoding="utf-8")


@scenario
def native_picker(s):
    pane = s.shell()
    prepare_child_prompt(s)
    import_file(s, fixture(s.root / "alpha.yaml", "alpha-context"),
                "--name", "Twin", "--group", "Platform", "--tags", "shared,blue")
    import_file(s, fixture(s.root / "beta.yaml", "beta-context"),
                "--name", "Twin", "--group", "Platform", "--tags", "shared,green")
    paths = {match: next(path for path in s.config_files() if
                         f"current-context: {match}-context".encode() in s.config_files()[path])
             for match in ("alpha", "beta")}
    first = s.start(())
    screen = s.wait(pane, "Global default · Choose a context", "Name", "API Server", "Context",
                    "alpha.example.invalid", "beta.example.invalid", screen=True)
    s.check(len(re.findall(r"(?m)\bTwin #\d+\s+[^\n]+", screen)) == 2 and
            all(Path(path).stem not in screen for path in paths.values()),
            "同名候选以名称开头且不显示完整 ID")
    focused = next(line for line in screen.splitlines() if ">" in line and "Twin" in line)
    first_context = "alpha" if "alpha-context" in focused else "beta"
    other_context = "beta" if first_context == "alpha" else "alpha"
    focus_labels = {name: re.search(r"Twin #\d+", next(
        line for line in screen.splitlines() if f"{name}-context" in line and "Twin" in line)).group()
        for name in ("alpha", "beta")}
    s.keys(pane, "Down")
    s.wait(pane, f">    {focus_labels[other_context]}", screen=True)
    s.keys(pane, "Up")
    s.wait(pane, f">    {focus_labels[first_context]}", screen=True)
    s.text(pane, "green")
    filtered = s.wait(pane, "│ / green", "beta-context", screen=True)
    s.check("alpha.example.invalid" not in filtered, "按标签过滤候选")
    s.keys(pane, "Enter")
    s.finish(first)
    beta = s.library / "configs" / paths["beta"]
    alpha = s.library / "configs" / paths["alpha"]
    s.check(s.default.readlink() == beta, "全局选择命中筛选后的受管文件")
    stale = s.start(("use",))
    s.wait(pane, "Global default · Choose a context", "API Server", screen=True)
    s.text(pane, "beta.example")
    s.wait(pane, "│ / beta.example", "beta-context", screen=True, missing=("alpha.example.invalid",))
    s.cli("use", alpha.stem)
    s.keys(pane, "Enter")
    s.finish(stale, code=1, expected=("Global default changed",))
    s.check(s.default.readlink() == alpha, "按过期菜单确认不能覆盖另一终端的全局切换")
    s.cli("use", beta.stem)
    serial = s.start(())
    s.wait(pane, "Global default · Choose a context", "API Server", screen=True)
    s.text(pane, "beta.example")
    filtered = s.wait(pane, "│ / beta.example", "beta.example.invalid", screen=True,
                      missing=("alpha.example.invalid",))
    s.check("alpha.example.invalid" not in filtered, "按 API 地址筛选候选")
    s.keys(pane, "Escape")
    s.finish(serial, code=2)
    serial = s.start(("use","Twin"))
    s.wait(pane, "Global default · Choose a context", screen=True)
    s.keys(pane, "Escape")
    s.finish(serial, code=2)
    s.check(s.default.readlink() == beta, "Esc 取消不改变全局软链")
    s.language("zh-CN")
    serial = s.start(("shell","Twin"))
    s.wait(pane, "当前会话", "上下文", screen=True)
    s.text(pane, "blue")
    s.wait(pane, "blue", "alpha-context", screen=True)
    s.keys(pane, "Enter")
    s.wait(pane, "__KN_CHILD_READY__", command=serial)
    s.command(("current","--get-context"),expected=("alpha-context",))
    s.input(pane,"exit")
    s.finish(serial)
    s.check(s.default.readlink() == beta, "会话选择不切换全局")
    s.language("en")
    fallback = s.cli("use", "Twin", stdin=b"1\n", expected=("1. ", "2. ", "Twin", "* Twin"))
    s.check(b"Switched global default" in fallback.stdout and s.default.readlink() in (alpha,beta),
            "编号回退选择候选并更新默认入口")


def stale_picker(s, args, title):
    pane = s.shell()
    import_file(s, fixture(s.root / "base.yaml", "base"))
    s.cli("use", "base")
    original = s.default.readlink()
    source = fixture(s.root / "target.yaml", "target", server="https://old.example.invalid")
    import_file(s, source)
    target = entry_id(s, "target")
    serial = s.start(args)
    s.wait(pane, title, "old.example.invalid", screen=True)
    s.text(pane, "target")
    s.wait(pane, "│ / target", "old.example.invalid", screen=True, missing=("base.example.invalid",))

    fixture(source, "target", namespace="rotated", server="https://new.example.invalid")
    import_file(s, source, "--refresh")
    s.check(entry_id(s, "target") == target, "另一进程刷新后仍为原 ID")
    s.cli("show", target, expected=("new.example.invalid", "rotated"), absent=("old.example.invalid",))
    refreshed = s.config_files()
    s.wait(pane, "│ / target", "old.example.invalid", screen=True, missing=("new.example.invalid",))
    s.keys(pane, "Enter")
    s.finish(serial, code=1, expected=("switch target changed", "select it again"),
             absent=("Switched global default", "Entered isolated shell", SECRET))
    s.check(s.default.readlink() == original and s.config_files() == refreshed,
            "过期选择不改变全局软链和刷新后的受管文件")


@scenario
def stale_global_picker(s):
    stale_picker(s, (), "Global default · Choose a context")


@scenario
def stale_shell_picker(s):
    # 旧版若误启动子进程，记录启动事实并立即退出，避免等待交互输入。
    sentinel = s.bin_dir / "shell-sentinel"
    sentinel.write_text('#!/bin/sh\n: > "$HOME/shell-started"\nexit 37\n', encoding="utf-8")
    sentinel.chmod(0o700)
    stale_picker(s, ("shell", "--shell", sentinel), "Current session · Choose a context")
    s.check(not (s.home / "shell-started").exists() and not list(s.root.glob("kubenav-*")),
            "过期选择未启动子 shell，也未遗留会话目录")


@scenario
def zsh_sessions_protocol(s):
    alpha, beta = s.shell("alpha"), s.shell("beta")
    prepare_child_prompt(s)
    for name in ("alpha", "beta", "global"):
        import_file(s, fixture(s.root / f"{name}.yaml", f"context-{name}", namespace=f"ns-{name}"))
    ids = {name: entry_id(s, name) for name in ("alpha", "beta", "global")}
    paths = {name: managed(s, entry) for name, entry in ids.items()}
    files = s.config_files()
    s.cli("use","global", expected=("Switched global default:", "global", ids["global"]))
    for pane in (alpha, beta):
        s.command(f"source {shlex.quote(str(PLUGIN))}", pane=pane)
    select = s.start("kn -e", pane=alpha)
    s.wait(alpha, "Current terminal", "alpha", screen=True)
    s.text(alpha, "alpha")
    s.keys(alpha, "Enter")
    s.finish(select, pane=alpha)
    s.command(f"kn --env {ids['beta']}", pane=beta)
    for pane in (alpha, beta):
        s.command(f"[[ $(kubenav current --get-config-name) == {pane} && "
                  f"$KUBECONFIG == $(kubenav path {pane}) ]]", pane=pane)
        s.command("kn --unset && [[ -z ${KUBECONFIG+x} && $(kubenav current --get-config-name) == global ]]", pane=pane)
    s.check(s.default.readlink() == paths["global"], "快捷入口只切换各自的 KUBECONFIG")
    sessions = {}
    for pane in (alpha,beta):
        sessions[pane] = s.start(("shell",pane),pane=pane)
        s.wait(pane, "__KN_CHILD_READY__", f"Entered isolated shell: {pane}", f"ns-{pane}",
               "use and ns affect only this copy.", "Type exit to return.", command=sessions[pane])
        s.command(f"source {shlex.quote(str(PLUGIN))} && test -n \"$KUBENAV_SESSION\"", pane=pane)
    for name in ("alpha", "beta", "global"):
        s.cli("use", ids[name])
    s.check(s.default.readlink() == paths["global"], "第三个全局选择独立于两个 zsh")
    def assert_scope(scope, name, namespace, *prefix, env=None):
        raw=s.cli(*prefix,"current","-o","json",env=env,absent=(SECRET,)).stdout
        value=json.loads(raw)
        expected={"id":ids[name],"name":name} if name else None
        s.check(set(value)=={"scope","entry","globalDefault","effective","configPaths"} and
                value["scope"]==scope and value["entry"]==expected and
                value["globalDefault"]=={"id":ids["global"],"name":"global"} and
                value["effective"]["namespace"]==namespace and value["configPaths"],
                f"{scope} 实际作用域、来源、全局默认与 namespace 一致")
        return value
    assert_scope("global","global","ns-global")
    assert_scope("run","alpha","isolated","run","alpha","-n","isolated","--","kubenav")
    for pane in (alpha,beta):
        s.command(("shell","alpha","-n",f"team-{pane}"),pane=pane, expected=("Switched session",),
                  absent=("Entered isolated shell", "Returned to the parent shell."))
        s.command("kubenav current -o json > scope.json",pane=pane)
        value=json.loads((s.root/"scope.json").read_text())
        s.check(value["scope"]=="session" and value["entry"]["id"]==ids["alpha"] and
                value["effective"]["namespace"]==f"team-{pane}" and
                value["globalDefault"]["id"]==ids["global"],"同源会话使用各自的临时 namespace")
    for pane in (alpha,beta):
        s.command(("current","--get-namespace"),pane=pane,expected=(f"team-{pane}",))
    s.command("kubenav run alpha -n left -- kubenav current --get-namespace > left.out & p=$!; "
              "kubenav run alpha -n right -- kubenav current --get-namespace > right.out && "
              "wait $p && [[ $(<left.out) == left && $(<right.out) == right && "
              "$(kubenav current --get-namespace) == team-alpha ]]",pane=alpha)
    s.command(("shell","--shell","bash"),pane=alpha,code=1,expected=("exit the session",))
    s.command(("shell","beta","--shell","bash"),pane=alpha,code=1)
    s.command(("current","--get-namespace"),pane=alpha,expected=("team-alpha",))
    for pane in (alpha, beta):
        s.command(("shell",pane),pane=pane)
        target = shlex.quote(str(paths[pane]))
        s.command(f"[[ $KUBECONFIG != {target} && $(kubenav path) == $KUBECONFIG && "
                  f"$(kubenav current --get-namespace) == ns-{pane} ]]", pane=pane)
        s.command("kn missing", pane=pane, code=1)
        s.command("kn -e global", pane=pane, code=1)
        s.command("kn --unset", pane=pane, code=1)
        s.command(f"[[ $(kubenav current --get-config-name) == {pane} ]]", pane=pane)
        s.command(("ns","local"),pane=pane)
        s.command(("shell","global"),pane=pane)
        s.command(f"kn {pane} && [[ $(kubenav current --get-namespace) == ns-{pane} ]]",pane=pane)
        s.wait(pane, "Entered isolated shell:", command=sessions[pane],
               missing=("Returned to the parent shell.",))
        s.input(pane,"exit")
        log = s.finish(sessions[pane], pane=pane, expected=("Returned to the parent shell.",))
        s.check(log.count("Entered isolated shell:") == log.count("Returned to the parent shell.") == 1,
                "原地切换不重复输出独立会话的进入和返回提示")
    s.check(s.config_files() == files, "反复切换未新增或改写受管文件")

    # 等到子命令真正写出副本路径，再验证前台作业控制。
    record = s.root / "foreground-path"
    s.input(alpha, "kubenav run alpha -- sh -c " + shlex.quote(
        'test -t 0 && test -t 1 && echo "$KUBECONFIG" > foreground-path && '
        'printf "ready-%s\\n" foreground && while read -r line; do printf "received:%s\\n" "$line"; '
        'case "$line" in resize-*) while [ "$(stty size)" != "30 ${line#resize-}" ]; do sleep 0.05; done; stty size;; esac; done'))
    s.wait(alpha, "ready-foreground")
    copy = Path(record.read_text().strip())
    s.check(copy.is_file() and copy != paths["alpha"], "前台 run 使用独立副本")
    for width in (80,120):
        s.mux("resize-window","-t",f"={alpha}:0","-x",str(width),"-y","30")
        s.input(alpha,f"resize-{width}")
        s.wait(alpha,f"received:resize-{width}",f"30 {width}")
    s.mux("resize-window","-t",f"={alpha}:0","-x","180","-y","42")
    s.keys(alpha, "C-z")
    s.wait(alpha, "suspended")
    s.check(copy.exists(), "挂起期间保留副本")
    s.input(alpha, "fg")
    s.input(alpha, "continued-input")
    s.wait(alpha, "received:continued-input")
    s.keys(alpha, "C-c")
    s.input(alpha, "printf 'after-%s\\n' interrupt")
    s.wait(alpha, "after-interrupt")
    s.command("test ! -e \"$(cat foreground-path)\"", pane=alpha)
    s.check(not copy.exists(), "恢复前台后 Ctrl+C 回收副本")

    # 在 zsh 中调用真实补全函数，替换 compadd 以核对它提交给补全系统的候选。
    s.command("(autoload -Uz compinit; compinit -D -i; "
              f"source {shlex.quote(str(PLUGIN))}; [[ ${{_comps[kubenav]}} == _kubenav_complete ]] && "
              "function compadd() { offered+=(\"$@\"); }; words=(kubenav ''); CURRENT=2; "
              "_kubenav_complete && (( ${offered[(Ie)restore]} && ${offered[(Ie)shell]} "
              "&& ! ${offered[(Ie)alpha]} )); offered=(); words=(kubenav current --); CURRENT=3; "
              "_kubenav_complete && (( ${offered[(Ie)--get-config-name]} && ${offered[(Ie)--get-context]}"
              " && ${offered[(Ie)--get-user]} && ${offered[(Ie)--get-cluster]} "
              " && ${offered[(Ie)--schema]} )))", pane=alpha)
    complete = "".join(f"{entry}\n{name}\n" for name, entry in
                       sorted(ids.items(), key=lambda item: item[1])).encode()
    for language in ("en", "zh-CN"):
        s.language(language)
        plain(s.cli("path", ids["alpha"]), os.fsencode(paths["alpha"]) + b"\n", s,
              f"{language} path 输出原始路径字节")
        plain(s.cli("__kn_env", "select", ids["alpha"]), os.fsencode(paths["alpha"]) + b"\n", s,
              f"{language} kn -e 仅返回校验后的路径")
        plain(s.cli("current", "--prompt"), b"global\ncontext-global\nns-global\n", s,
              f"{language} current --prompt 输出既有字段与顺序")
        plain(s.cli("__complete"), complete, s, f"{language} __complete 输出无诊断的 ID/名称对")
    s.language("en")
    wrapper = s.cli("-e", "alpha", code=1,env={"_KSWITCH_ZSH_WRAPPER": "1"})
    s.check(not wrapper.stdout and s.default.readlink()==paths["global"],"旧包装调用失败且不改变全局")
    for field, value in (("config-name", "global"), ("context", "context-global"),
                         ("user", "fixture-user"), ("cluster", "fixture-cluster")):
        plain(s.cli("current", f"--get-{field}"), (value + "\n").encode(), s,
              f"getter {field} 仅输出一行")
    s.cli("current", "--get-user", "--get-context", code=1)
    outside = fixture(s.root / "outside.yaml", "outside-context", auth={},
                      server="https://127.0.0.1:1")
    external = {"KUBECONFIG": f"{outside}{os.pathsep}{paths['alpha']}"}
    value=assert_scope("environment",None,"lab",env=external)
    s.check(value["configPaths"]==[str(outside),str(paths["alpha"])],"外部多路径保持原始优先级")
    plain(s.cli("current", "--get-config-name", env=external), b"outside-context\n", s,
          "库外 context 名称及 KUBECONFIG 合并顺序优先于默认")
    plain(s.cli("current", "--get-user", env=external), b"\n", s, "未配置用户时输出空行")
    import_file(s, fixture(s.root / "reserved.yaml", "reserved"), "--name", "current")
    import_file(s, fixture(s.root / "literal.yaml", "literal"), "--name=--literal")
    plain(s.cli("current", "--get-context"), b"context-global\n", s, "子命令优先于同名条目")
    s.cli("use", "--", "--literal", expected=("Switched global default:", "--literal"))


def select_search(s, pane, query):
    s.keys(pane, "/")
    s.wait(pane, "Search names, groups and tags", screen=True)
    s.input(pane, query)
    s.wait(pane, f"/ {query}", screen=True, missing=(f"Search: {query}",))


def dismiss_message(s, pane):
    s.keys(pane, "Enter")
    s.wait(pane, "/ Search", screen=True, missing=("Enter / Esc Close",))


def exec_fixture(s, name, *contexts):
    marker = s.root / "exec-called"
    sentinel = s.root / "auth-sentinel"
    sentinel.write_text(f"#!/bin/sh\n: > {shlex.quote(str(marker))}\nexit 91\n", encoding="utf-8")
    sentinel.chmod(0o700)
    src = fixture(s.root / name, *contexts, auth={"exec": {
        "apiVersion": "client.authentication.k8s.io/v1", "command": str(sentinel),
        "interactiveMode": "Never"}})
    return src, marker


@scenario
def tui_shared(s):
    pane = s.shell()
    seed, marker = exec_fixture(s, "seed.yaml", "seed-context")
    import_file(s, seed, "--name", "Seed", "--group", "Core")
    candidate, _ = exec_fixture(s, "candidate file.yaml", "first-context", "second-context")
    original = candidate.read_bytes()
    command = s.start(("tui",))
    s.wait(pane, "KubeNav", "Context library", "1 context", ">   Seed",
           "Global default: Outside the library or unset", screen=True)
    original_seed = seed.read_text(encoding="utf-8")
    # 长地址无法在最小窗口一屏显示。直接确认只能推进预览，不能提交。
    files = s.config_files()
    seed.write_text(original_seed.replace("seed.example.invalid", "new-" + "x" * 48 + ".example.invalid"), encoding="utf-8")
    s.mux("resize-window", "-t", f"={pane}:0", "-x", "36", "-y", "12")
    s.wait(pane, "u Switch", "? Help", "q Quit", screen=True)
    s.keys(pane, "R")
    s.wait(pane, "API changed", "> Cancel", "Refresh from source", screen=True)
    s.keys(pane, "y")
    s.wait(pane, "Review API before confirming", "> Cancel", screen=True)
    s.keys(pane, "Escape")
    s.wait(pane, "Cancelled.", screen=True)
    s.check(s.config_files() == files, "刷新地址未展示完整时按 y 再取消，受管文件不变")
    s.mux("resize-window", "-t", f"={pane}:0", "-x", "120", "-y", "32")
    s.wait(pane, "Actions", ">   Seed", screen=True)
    seed.write_text(original_seed.replace("seed.example.invalid", "fresh.invalid"), encoding="utf-8")
    import_file(s, seed, "--refresh")
    s.keys(pane, "Enter")
    s.wait(pane, "Context details", "seed-context", "fixture-cluster", "fresh.invalid", screen=True)
    seed.write_text(original_seed, encoding="utf-8")
    import_file(s, seed, "--refresh")
    dismiss_message(s, pane)
    s.keys(pane, "u")
    s.wait(pane, "switch target changed", "select it again", screen=True)
    s.check(not s.default.is_symlink() and not s.default.exists(), "详情后的刷新不得让 TUI 误切换")
    dismiss_message(s, pane)
    old_id = entry_id(s, "Seed")
    s.keys(pane, "Enter")
    s.wait(pane, "Context details", "seed.example.invalid", screen=True)
    replacement, _ = exec_fixture(s, "replacement.yaml", "replacement-context")
    import_file(s, replacement, "--name", "Seed", "--group", "Core")
    s.cli("rm", old_id, stdin=b"y\n")
    dismiss_message(s, pane)
    s.keys(pane, "u")
    s.wait(pane, "selected entry no longer exists", "select the target again", screen=True)
    s.check(not s.default.is_symlink() and not s.default.exists(), "删除后不得切到同名条目")
    dismiss_message(s, pane)
    for confirm in (None, False, True):
        s.keys(pane, "a")
        s.wait(pane, "Import source", "Local kubeconfig file", screen=True)
        s.keys(pane, "Enter")
        s.wait(pane, "Local kubeconfig path", screen=True)
        s.text(pane, "candi")
        typing = s.wait(pane, "Local kubeconfig path", "candi", screen=True)
        s.check("Reading…" not in typing, "输入本地文件路径时不显示 Reading…")
        s.keys(pane, "Tab")
        s.wait(pane, candidate.name, screen=True)
        s.keys(pane, "Enter")
        s.wait(pane, "Select contexts", "> [x] * first-context", "[ ]   second-context",
               "* = source current context", screen=True)
        if confirm is None:
            s.keys(pane, "a", "F1")
            s.wait(pane, "Context details", "first-context", candidate.name, screen=True)
            s.keys(pane, "Escape")
            s.wait(pane, "[x]   second-context", screen=True)
            s.keys(pane, "Enter")
            s.wait(pane, "Management info 1/2", "Esc Cancel batch", screen=True)
            s.keys(pane, "Tab", "Tab", "Tab", "Tab", "Enter")
            s.wait(pane, "Management info 2/2", screen=True)
            s.keys(pane, "F1")
            s.wait(pane, "Context details", "Ctrl-U", "/cancel", screen=True)
            s.keys(pane, "Escape")
            s.wait(pane, "Management info 2/2", screen=True)
            s.keys(pane, "Escape")
            s.wait(pane, "Batch cancelled. Nothing saved.", "1 context", screen=True)
            s.check(len(json.loads(s.cli("ls", "-o", "json").stdout)) == 1, "取消第二项不写入第一项")
            continue
        s.keys(pane, "Space", "Down", "Space")
        s.wait(pane, "[ ] * first-context", "> [x]   second-context", screen=True)
        s.keys(pane, "Enter")
        s.wait(pane, "Management info", "Context: second-context", "> Name:", screen=True)
        s.keys(pane, "C-u")
        s.text(pane, "Lab")
        for text in ("West", "blue", "synthetic import"):
            s.keys(pane, "Tab")
            s.text(pane, text)
        s.keys(pane, "Tab", "Enter")
        s.wait(pane, "Import preview", "add: Lab", "Context: second-context", "> Cancel",
               "[y/N]", screen=True)
        s.cli("show", "Lab", code=1)
        if confirm:
            s.keys(pane, "Down")
        s.keys(pane, "Enter")
        if not confirm:
            s.wait(pane, "1 context", "Cancelled.", screen=True, missing=("Import preview",))
            s.cli("show", "Lab", code=1)
    s.wait(pane, "Saved 1 entries", "2 contexts", ">   Lab", screen=True)
    lab_id = entry_id(s, "Lab")
    s.cli("show", lab_id, expected=("second-context", "West", "blue", "synthetic import"))
    s.check(candidate.read_bytes() == original and not marker.exists(),
            "TUI 导入保留源文件且不执行认证程序")

    before = json.loads(s.cli("ls", "-o", "json").stdout)
    files = s.config_files()
    s.keys(pane, "Space", "Down", "Space")
    s.wait(pane, "2 checked", screen=True)
    select_search(s, pane, "blue")
    s.wait(pane, "1/2 contexts", "Lab", "1 hidden by filters", screen=True)
    for confirm in (False, True):
        s.keys(pane, "E")
        s.wait(pane, "Batch edit", "> Keep group", screen=True)
        s.keys(pane, "Enter")
        s.wait(pane, "Add tags", screen=True)
        s.input(pane, "shared-tag")
        s.wait(pane, "Remove tags", screen=True)
        s.keys(pane, "Enter")
        s.wait(pane, "Batch edit preview", "> Cancel", "1 checked entries hidden",
               *(row["id"] for row in before), screen=True)
        if confirm:
            s.keys(pane, "Down")
        s.keys(pane, "Enter")
        if not confirm:
            s.wait(pane, "Cancelled.", "2 checked", screen=True)
            s.check(json.loads(s.cli("ls", "-o", "json").stdout) == before, "批量预览默认取消，所有元数据不变")
    s.wait(pane, "Entries updated: 2", screen=True, missing=("2 checked",))
    expected = [dict(row, tags=[*row["tags"], "shared-tag"]) for row in before]
    s.check(json.loads(s.cli("ls", "-o", "json").stdout) == expected and s.config_files() == files,
            "批量提交包含筛选隐藏项，仅追加指定标签，ID、管理信息其余字段和 YAML 字节不变")
    s.keys(pane, "x", "g")
    s.wait(pane, "Filter by exact group", screen=True)
    s.input(pane, "West")
    s.wait(pane, "Group: West", "1/2 contexts", screen=True)
    s.keys(pane, "s")
    s.wait(pane, "Filter by exact probe status", "not probed", screen=True)
    s.keys(pane, "Down", "Enter")
    s.wait(pane, "Probe: not probed", "1/2 contexts", ">   Lab", screen=True)
    s.keys(pane, "Left")
    s.wait(pane, "> l  Catalog", screen=True)
    s.mux("resize-window", "-t", f"={pane}:0", "-x", "60", "-y", "12")
    s.wait(pane, "Group: West", "Probe: not probed", ">   Lab", "Enter Details",
           screen=True, missing=("Tab Actions",))
    s.mux("resize-window", "-t", f"={pane}:0", "-x", "120", "-y", "24")
    s.wait(pane, "Actions", ">   Lab", "Group: West", "Probe: not probed", screen=True)
    s.keys(pane, "e")
    s.wait(pane, "Management info", "Context: second-context", "synthetic import", screen=True)
    s.keys(pane, "C-u")
    s.text(pane, "Renamed")
    s.keys(pane, "Tab", "Tab", "Tab", "Tab", "Enter")
    s.wait(pane, "Edit preview", "Save this entry's management info", "Name (after): Renamed",
           "> Cancel", screen=True)
    s.keys(pane, "Down", "Enter")
    s.wait(pane, "Management info saved: Renamed", ">   Renamed", screen=True)
    s.cli("show", lab_id, expected=("Renamed", "synthetic import"))
    s.keys(pane, "u")
    s.wait(pane, "Switched global default: Renamed", "Global default: Renamed", "> * Renamed",
           screen=True)
    plain(s.cli("current", "--get-context"), b"second-context\n", s,
          "CLI 当前配置随 TUI 切换")
    s.keys(pane, "d")
    s.wait(pane, "Delete entry", "global default; switch it before deleting", lab_id,
           screen=True, missing=("[y/N]",))
    dismiss_message(s, pane)
    s.keys(pane, "p")
    s.wait(pane, "Service:", "Identity check:", "Review API attempts:", "external authentication required",
           "Enter / Esc Close", screen=True)
    dismiss_message(s, pane)
    s.cli("show", lab_id, expected=("external authentication required",))
    s.check(not marker.exists(), "TUI 探测仅记录需要外部认证，不执行程序")

    s.keys(pane, "x")
    s.wait(pane, "2 contexts", screen=True)
    select_search(s, pane, "Seed")
    s.keys(pane, "u")
    s.wait(pane, "Switched global default: Seed", "Global default: Seed", "> * Seed", screen=True)
    s.keys(pane, "x")
    s.wait(pane, "2 contexts", screen=True)
    select_search(s, pane, "Renamed")
    for confirm in (False, True):
        s.keys(pane, "d")
        s.wait(pane, "Delete entry", "Delete this entry and its credential file", lab_id,
               "Global default: not referenced", "> Cancel", "[y/N]", screen=True)
        if confirm:
            s.keys(pane, "Down")
        s.keys(pane, "Enter")
        if not confirm:
            s.wait(pane, "/ Renamed", "1/2 contexts", "Cancelled.", ">   Renamed",
                   screen=True, missing=("Delete entry",))
            s.cli("show", lab_id)
    s.wait(pane, "Deleted entry and credential file: Renamed", "0/1 contexts", "No contexts match",
           screen=True)
    s.cli("show", lab_id, code=1)
    s.check(not managed(s, lab_id).exists() and len(s.config_files()) == 1, "TUI 仅删除指定受管文件")
    s.keys(pane, "q")
    s.finish(command)


class ProbeAPI(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def respond(self, status, body):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        try:
            self.wfile.write(json.dumps(body).encode())
        except OSError:
            # 超时用例会在响应前离开。
            pass

    def record(self, expected_path, valid=True):
        credential = self.headers.get("Authorization", "")
        prefix = f"Bearer {SECRET}-"
        label = credential.removeprefix(prefix) if credential.startswith(prefix) else ""
        with self.server.lock:
            self.server.requests.append((label, self.command, self.path, valid and self.path == expected_path))
        return label

    def do_GET(self):
        label = self.record("/version")
        version = "v1.27.10" if label in ("legacy", "unsupported") else "v1.35.7"
        self.respond(200, {"gitVersion": "v1.34.8" if label == "rotating" else version})

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        version = {REVIEW_PATH: "v1", REVIEW_BETA_PATH: "v1beta1",
                   REVIEW_ALPHA_PATH: "v1alpha1"}.get(self.path)
        expected = {**REVIEW, "apiVersion": f"authentication.k8s.io/{version}"}
        label = self.record(self.path, version is not None and json.loads(body) == expected and
                            self.headers.get("Content-Type") == "application/json")
        if label == "slow":
            time.sleep(1.8)
        if (label == "unsupported" or (label == "legacy" and version != "v1beta1") or
                (label == "alpha-only" and version != "v1alpha1")):
            self.respond(404, {"kind": "Status"})
            return
        if label == "bad-response":
            self.respond(201, {"kind": "Status"})
            return
        status = {"denied": 401, "forbidden": 403, "server-error": 503}.get(label, 201)
        self.respond(status, {"kind": "SelfSubjectReview",
                              "status": {"userInfo": {"username": "fixture-user"}}})
        if label == "rotating":
            # 身份响应以 EOF 结束。先送出旧身份，再等刷新提交后才关闭连接。
            self.server.review_sent.set()
            self.server.refreshed.wait(timeout=10)


@scenario
def namespace_switch(s):
    openssl = shutil.which("openssl")
    s.check(openssl is not None, "找到用于生成一次性回环 TLS 证书的 openssl")
    cert, key, config = s.root / "cert.pem", s.root / "key.pem", s.root / "openssl.cnf"
    config.write_text("[req]\nprompt=no\ndistinguished_name=dn\nx509_extensions=ext\n"
                      "[dn]\nCN=127.0.0.1\n[ext]\nsubjectAltName=IP:127.0.0.1\n",
                      encoding="utf-8")
    result = subprocess.run([openssl, "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                             "-days", "1", "-config", str(config), "-out", str(cert),
                             "-keyout", str(key)], env=s.env, cwd=s.root, capture_output=True,
                            stdin=subprocess.DEVNULL, timeout=10)
    s.check(result.returncode == 0, "创建只在本次回环服务使用的 TLS 证书")
    cluster = {"certificate-authority-data": base64.b64encode(cert.read_bytes()).decode()}
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    with ThreadingHTTPServer(("127.0.0.1", 0), NamespaceAPI) as api:
        api.socket = tls.wrap_socket(api.socket, server_side=True)
        api.requests, api.lock = [], threading.Lock()
        worker = threading.Thread(target=api.serve_forever, daemon=True)
        worker.start()
        try:
            namespace_cases(s, api, cluster)
        finally:
            api.shutdown()
            worker.join(timeout=2)


class NamespaceAPI(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_GET(self):
        credential = self.headers.get("Authorization", "")
        with self.server.lock:
            self.server.requests.append((credential, self.path))
        if self.path.startswith("/api/v1/namespaces"):
            if credential.endswith("-slow"):
                time.sleep(2)
            body = {"items": [{"metadata": {"name": name}} for name in
                              ("apps", "default", "kube-system", "team-a")]}
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            try:
                self.wfile.write(json.dumps(body).encode())
            except OSError:
                pass
        else:
            self.send_response(404)
            self.end_headers()


def namespace_cases(s, api, cluster):
    pane = s.shell()
    server = f"https://127.0.0.1:{api.server_port}"
    lab = fixture(s.root / "lab.yaml", "lab-context", namespace="default", server=server, cluster=cluster)
    import_file(s, lab, "--name", "Lab")
    lab_id = entry_id(s, "Lab")
    s.cli("use", "Lab")

    def request_count():
        with api.lock:
            return len(api.requests)

    begin = request_count()
    s.cli("ns", "team-a", expected=("Updated namespace: team-a (Lab)", "shared managed entry"))
    s.cli("current", expected=("Namespace: team-a",))
    content = managed(s, lab_id).read_text(encoding="utf-8")
    s.check("namespace: team-a" in content and entry_id(s, "Lab") == lab_id,
            "命名空间持久化到受管 YAML，条目 ID 不变")

    other = fixture(s.root / "other.yaml", "other-context", namespace="staging",
                    server="https://127.0.0.1:1")
    import_file(s, other, "--name", "Other")

    serial = s.start(("ns",))
    menu = s.wait(pane, "Choose a namespace", "apps", "kube-system", "team-a", screen=True)
    row = next(line for line in menu.splitlines() if "team-a" in line)
    s.check("> *" in row and "staging" not in menu and "Shared entry" in menu and "lab-context" in menu,
            "在线候选以服务端为准，核对共享作用域、上下文和当前项焦点")
    s.keys(pane, "?")
    s.wait(pane, "Keyboard shortcuts", "? Back", screen=True)
    s.keys(pane, "Enter", "?")
    s.wait(pane, "> *  team-a", screen=True)
    s.text(pane, "apps")
    s.wait(pane, "Search: apps", "apps", screen=True)
    s.keys(pane, "Enter")
    s.wait(pane, "Updated namespace: apps (Lab)", "shared managed entry", screen=True)
    s.finish(serial)
    with api.lock:
        seen = api.requests[begin:]
    s.check(bool(seen) and all(path.startswith("/api/v1/namespaces") for _, path in seen) and
            all(credential.startswith("Bearer " + SECRET) for credential, _ in seen),
            "在线候选使用当前凭据，且只请求命名空间接口")
    s.cli("current", expected=("Namespace: apps",))
    s.check("namespace: apps" in managed(s, lab_id).read_text(encoding="utf-8"),
            "选择器确认同样写回受管条目")

    s.cli("ns", "Bad_Name", code=1, expected=("must be lowercase",))
    s.check("namespace: apps" in managed(s, lab_id).read_text(encoding="utf-8"),
            "非法名称被拒绝且不改配置")

    offline, marker = exec_fixture(s, "exec.yaml", "exec-context")
    import_file(s, offline, "--name", "Exec")
    s.cli("use", "Exec")
    begin = request_count()
    serial = s.start(("ns",))
    s.wait(pane, "Server namespaces unavailable (external authentication required)",
           "Choose a namespace", "staging", screen=True)
    s.text(pane, "staging")
    s.keys(pane, "Enter")
    s.wait(pane, "Updated namespace: staging (Exec)", "shared managed entry", screen=True)
    s.finish(serial)
    s.check(request_count() == begin and not marker.exists(),
            "exec 认证条目离线兜底并说明原因，且不执行认证程序")
    s.cli("current", expected=("Namespace: staging",))

    slow = fixture(s.root / "slow.yaml", "slow-context", namespace="default",
                   server=server, cluster=cluster, auth={"token": f"{SECRET}-slow"})
    import_file(s, slow, "--name", "Slow")
    s.cli("use", "Slow")
    begin = time.monotonic()
    serial = s.start(("ns",))
    s.wait(pane, "Loading namespaces from the server…", "Choose a namespace", screen=True)
    latency = time.monotonic() - begin
    s.check(latency < 1.0, f"加载提示在 {latency * 1000:.0f}ms 内出现")
    loaded = s.wait(pane, "team-a", screen=True)
    s.check("Server namespaces unavailable" not in loaded and "staging" not in loaded,
            "服务端列表到达后替换本地候选并移除加载提示")
    s.keys(pane, "Escape")
    s.finish(serial, code=2)
    s.cli("current", expected=("Namespace: default",))

    outside = fixture(s.root / "outside.yaml", "outside-context", namespace="default",
                      server=server, cluster=cluster)
    original = outside.read_bytes()
    s.cli("ns", "apps", env={"KUBECONFIG": str(outside)}, code=1,
          expected=("not a managed entry",))
    s.check(outside.read_bytes() == original, "库外配置拒绝命名空间切换且文件不变")


@scenario
def probe_loopback(s):
    openssl = shutil.which("openssl")
    s.check(openssl is not None, "找到用于生成一次性回环 TLS 证书的 openssl")
    cert, key, config = s.root / "cert.pem", s.root / "key.pem", s.root / "openssl.cnf"
    config.write_text("[req]\nprompt=no\ndistinguished_name=dn\nx509_extensions=ext\n"
                      "[dn]\nCN=127.0.0.1\n[ext]\nsubjectAltName=IP:127.0.0.1\n",
                      encoding="utf-8")
    result = subprocess.run([openssl, "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                             "-days", "1", "-config", str(config), "-out", str(cert),
                             "-keyout", str(key)], env=s.env, cwd=s.root, capture_output=True,
                            stdin=subprocess.DEVNULL, timeout=10)
    s.check(result.returncode == 0, "创建只在本次回环服务使用的 TLS 证书")
    cluster = {"certificate-authority-data": base64.b64encode(cert.read_bytes()).decode()}
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    with ThreadingHTTPServer(("127.0.0.1", 0), ProbeAPI) as api:
        api.socket = tls.wrap_socket(api.socket, server_side=True)
        api.requests, api.lock = [], threading.Lock()
        worker = threading.Thread(target=api.serve_forever, daemon=True)
        worker.start()
        try:
            probe_cases(s, api, cluster)
        finally:
            api.shutdown()
            worker.join(timeout=2)


def probe_mixed_batch(s, api, cluster, server):
    library = s.root / "batch-library"
    env = {"KUBENAV_HOME": str(library)}
    for label in ("allowed", "denied", "broken", "rotating"):
        source = fixture(s.root / f"batch-{label}.yaml", label, server=server, cluster=cluster,
                         auth={"token": f"{SECRET}-{label}"})
        s.cli("import", "--no-edit", "--name", label, source, env=env, stdin=b"y\n",
              expected=("Saved",), absent=(SECRET,))
    ids = {name: entry for entry, name in script_entries(s, env)}
    (library / "configs" / f"{ids['broken']}.yaml").write_text(f"invalid: [{SECRET}", encoding="utf-8")
    rotated = fixture(s.root / "batch-rotating.yaml", "rotating", server=server, cluster=cluster,
                      namespace="refreshed", auth={"token": f"{SECRET}-new"})
    api.review_sent, api.refreshed = threading.Event(), threading.Event()
    with subprocess.Popen([s.binary, "probe", "--all", "-o", "json"], cwd=s.root, env={**s.env, **env},
                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as probe:
        try:
            s.check(api.review_sent.wait(timeout=10), "旧凭据的身份响应已发出")
            s.cli("import", "--refresh", "--no-edit", rotated, env=env, stdin=b"y\n",
                  expected=("Saved",), absent=(SECRET,))
        finally:
            api.refreshed.set()
        stdout, stderr = probe.communicate(timeout=15)
    s.check(probe.returncode == 1, "四目标混合探测退出 1")
    s.match((stdout + stderr).decode(), absent=(SECRET, "fixture-user", "userInfo", str(library)))
    rows = json.loads(stdout)
    by_id = {row["id"]: row for row in rows}
    s.check(len(rows) == 3 and set(by_id) == {ids[name] for name in ("allowed", "denied", "rotating")},
            "仅三个已完成目标各返回一行，不可读目标没有结果行")
    for name, version, identity, success in (("allowed", "v1.35.7", "verified", True),
                                             ("denied", "v1.35.7", "failed", False),
                                             ("rotating", "v1.34.8", "verified", True)):
        row = by_id[ids[name]]
        s.check(row["name"] == name and row["success"] is success and
                row["service"] == {"status": "available", "version": version} and
                row["authentication"]["status"] == identity, f"{name} 的实时结果按 ID 归属正确")
    lines = stderr.decode().splitlines()
    for name in ("denied", "broken", "rotating"):
        s.check(any(ids[name] in line and sum(entry in line for entry in ids.values()) == 1
                    for line in lines), f"{name} 的诊断行单独包含目标 ID")
    current = json.loads(s.cli("show", ids["rotating"], "-o", "json", env=env, absent=(SECRET,)).stdout)
    s.check(current["namespace"] == "refreshed" and current["probe"] == {"status": "", "version": "", "time": ""},
            "刷新保留原 ID 和新命名空间，旧凭据的实时结果未写入历史")


def probe_cases(s, api, cluster):
    s.shell()
    server = f"https://127.0.0.1:{api.server_port}"
    for label in ("allowed", "denied", "forbidden", "slow", "tls"):
        import_file(s, fixture(s.root / f"{label}.yaml", label, server=server,
                               cluster=cluster if label != "tls" else {},
                               auth={"token": f"{SECRET}-{label}"}))
    allowed = entry_id(s, "allowed")

    def request_count():
        with api.lock:
            return len(api.requests)

    def verify_requests(begin, *labels):
        with api.lock:
            requests = Counter(api.requests[begin:])
        expected = Counter((label, method, path, True) for label in labels
                           for method, path in (("GET", "/version"), ("POST", REVIEW_PATH)))
        s.check(requests == expected,
                f"核对回环版本、身份检查的请求路径和协议（{len(expected)} 条）")

    version = "v1.35.7"

    def probe_entry(output, name, *fields):
        # 行宽可能改变字段所在行；按条目及字段标签核对归属，不断言边框或列距。
        rows = re.split(r"(?m)^ {2}(?=\S)", output)
        entry = next((row for row in rows[1:] if row.split(maxsplit=1)[0] == name), "")
        text = re.sub(r"\s+", " ", entry)
        s.check(all(field in text for field in fields), f"探测条目 {name} 的字段与值正确")

    output = s.command(("probe", "--timeout", "1s", allowed))
    probe_entry(output, "allowed", "Service: available", f"Kubernetes version: {version}",
                "Identity check: identity verified", "Review API attempts: v1:201")
    verify_requests(0, "allowed")
    s.cli("use", allowed)
    begin = request_count()
    s.command(("probe", "--timeout", "1s"), expected=("available", version))
    verify_requests(begin, "allowed")
    begin = request_count()
    output = s.command(("probe", "--all", "--timeout", "700ms"), code=1)
    s.check(output.count("Probe results") == 1 and "one or more checks did not succeed" in output,
            "批量探测保留一份结果并说明部分检查失败")
    columns = [re.split(r" {2,}", line.strip()) for line in output.splitlines()]
    s.check(["Name", "Service", "Kubernetes version", "Identity check", "Review API attempts"] in columns,
            "宽屏批量探测按名称、服务、版本、身份、尝试链展示")
    for label, service, identity in (
        ("allowed", "available", "identity verified"),
        ("denied", "available", "identity authentication failed"),
        ("forbidden", "available", "permission denied"),
        ("slow", "available", "timeout"),
        ("tls", "TLS error", "TLS error"),
    ):
        matches = [row for row in columns if row[0] == label]
        s.check(len(matches) == 1 and len(matches[0]) == 5 and
                matches[0][1] == service and matches[0][3] == identity,
                f"批量探测 {label} 的服务状态与身份检查归属正确")
    verify_requests(begin, "allowed", "denied", "forbidden", "slow")
    begin = request_count()
    denied = entry_id(s, "denied")
    result = s.cli("probe", denied, "-o", "json", code=1, absent=(SECRET,))
    s.check(json.loads(result.stdout) == [{
        "id": denied, "name": "denied", "success": False,
        "service": {"status": "available", "version": version},
        "authentication": {"status": "failed", "attempts": [{"apiVersion": "v1", "httpStatus": 401}]},
    }], "服务成功但认证失败仍返回单元素数组，整体结论为失败")
    verify_requests(begin, "denied")
    begin = request_count()
    listing = s.command(("ls", "--status", "available"), expected=("denied", "forbidden", "slow"),
                        absent=("tls", SECRET, "past 24 hours", "kubenav probe", "* = global default"))
    s.command(("ls", "--help"), expected=("24", "kubenav show", "kubenav probe", "* = global default"))
    rows = [line.split() for line in listing.splitlines()]
    s.check(["denied", "lab", "authentication", "failed", version, server] in rows and
            ["*", "allowed", "lab", "available", version, server] in rows,
            "宽屏列表显示认证失败原因，保留全局标记，历史版本和 API 地址排在最后")
    s.command(("show", allowed), expected=("available", "v1.35.7"))
    verify_requests(begin)
    library_before = s.config_files()
    outside = fixture(s.root / "outside.yaml", "outside", server=server, cluster=cluster,
                      auth={"token": f"{SECRET}-outside"})
    s.cli("probe", env={"KUBECONFIG": str(outside)}, expected=("available", version))
    s.check(s.config_files() == library_before, "库外探测不落库")
    verify_requests(begin, "outside")
    begin = request_count()
    source = fixture(s.root / "allowed.yaml", "allowed", server=server, cluster=cluster,
                     namespace="refreshed", auth={"token": f"{SECRET}-allowed"})
    s.command(("import", "--no-edit", "--refresh", source), replies=((IMPORT, "y"),),
              expected=("Saved 1 entries.",))
    s.cli("show", allowed, expected=("not probed", "refreshed"), absent=("v1.35.7",))
    verify_requests(begin)
    copy_result = s.cli("run", allowed, "--", "kubenav", "probe", "-o", "json", absent=(SECRET,))
    copy_row, = json.loads(copy_result.stdout)
    s.check(copy_row["id"] is None and copy_row["name"] == "allowed" and copy_row["success"] is True,
            "独立副本探测使用实际 context，不认领来源 ID")
    s.cli("show", allowed, expected=("not probed", "refreshed"), absent=(version,))
    verify_requests(begin, "allowed")
    begin = request_count()
    probe_mixed_batch(s, api, cluster, server)
    verify_requests(begin, "allowed", "denied", "rotating")
    for label, identity, reviews, detail, known in (
        ("legacy", "identity verified", [REVIEW_PATH, REVIEW_BETA_PATH], "v1:404 → v1beta1:201",
         "v1.27.10"),
        ("alpha-only", "identity verified", [REVIEW_PATH, REVIEW_BETA_PATH, REVIEW_ALPHA_PATH],
         "v1:404 → v1beta1:404 → v1alpha1:201", version),
        ("unsupported", "identity unconfirmed: none of the review endpoints are supported",
         [REVIEW_PATH, REVIEW_BETA_PATH, REVIEW_ALPHA_PATH],
         "v1:404 → v1beta1:404 → v1alpha1:404", "v1.27.10"),
        ("bad-response", "invalid identity review response", [REVIEW_PATH], "v1:201", version),
        ("server-error", "identity review server error", [REVIEW_PATH], "v1:503", version),
    ):
        import_file(s, fixture(s.root / f"{label}.yaml", label, server=server, cluster=cluster,
                               auth={"token": f"{SECRET}-{label}"}))
        begin = request_count()
        output = s.command(("probe", label), expected=(known,))
        probe_entry(output, label, "Service: available", f"Kubernetes version: {known}",
                    f"Identity check: {identity}", f"Review API attempts: {detail}")
        with api.lock:
            requests = api.requests[begin:].copy()
        s.check([row[2] for row in requests if row[1] == "POST"] == reviews and
                sum(row[2] == "/version" for row in requests) == 1 and
                all(row[0] == label and row[3] for row in requests),
                f"{label} 的探测路径、回退顺序和请求版本正确")
    s.cli("use", "unsupported")
    s.language("zh-CN")
    result = s.cli("probe")
    probe_entry(result.stdout.decode(), "unsupported", "服务状态：可用", "身份检查：身份未确认：尝试的检查接口均不受支持",
                "检查接口尝试：v1:404 → v1beta1:404 → v1alpha1:404")
    s.check(result.stderr == b"" and b"\x1b" not in result.stdout,
            "中文探测以服务可用为准，身份接口缺失不报错，非终端结果无样式")
    s.cli("ls", "--status", "可用", expected=("unsupported",), absent=("tls",))

@scenario
def fake_ssh(s):
    remote = s.root / "remote"
    requested = "fixture dir/set's/config"
    (remote / requested).parent.mkdir(parents=True)
    fixture(remote / requested, "remote", auth={"tokenFile": "../auth/token.txt"})
    token = remote / "fixture dir/auth/token.txt"
    token.parent.mkdir()
    token.write_text(SECRET + "\n", encoding="utf-8")
    anchor = fixture(s.default.parent / "config-anchor", "anchor")
    s.default.symlink_to(anchor.name)
    directory = "./fixture dir/set's/"
    physical = (remote / directory).resolve(strict=True)
    paths = (str(physical / "config"), str(physical / "../auth/token.txt"))
    calls = s.root / "ssh-calls.jsonl"
    script = s.root / "fake-ssh.py"
    script.write_text(
        "import json, shlex, sys\n"
        "from pathlib import Path\n"
        f"paths = {paths!r}\n"
        f"remote = Path({str(remote)!r})\n"
        f"log = Path({str(calls)!r})\n"
        "assert sys.argv[1:-2] == ['-T', '-o', 'BatchMode=yes', '-o', 'ConnectTimeout=10', "
        "'-oControlMaster=no', '-oControlPersist=no', '--']\n"
        "host, command = sys.argv[-2:]\n"
        "tool, option, path, *rest = shlex.split(command)\n"
        "quoted = \"'\" + path.replace(\"'\", \"'\\\\''\") + \"'\"\n"
        "if tool == 'cd':\n"
        "    assert command == 'cd -P ' + quoted + ' && pwd -P'\n"
        "else:\n"
        "    assert command == 'cat < ' + quoted\n"
        "with log.open('a') as out:\n"
        "    print(json.dumps([host, path]), file=out)\n"
        "if host == 'fixture-broken':\n"
        "    print('synthetic stderr to be suppressed', file=sys.stderr)\n"
        "    sys.exit(255)\n"
        "assert host == 'fixture-host'\n"
        "if tool == 'cd':\n"
        f"    assert path == {directory!r}\n"
        "    print((remote / path).resolve(strict=True))\n"
        "else:\n"
        "    assert path in paths\n"
        "    sys.stdout.buffer.write(Path(path).read_bytes())\n",
        encoding="utf-8",
    )
    ssh = s.bin_dir / "ssh"
    ssh.write_text(f"#!/bin/sh\nexec {shlex.quote(sys.executable)} {shlex.quote(str(script))} \"$@\"\n",
                   encoding="utf-8")
    ssh.chmod(0o700)
    # 找不到模拟 ssh 时也不能回退到系统 ssh。
    s.env["PATH"] = str(s.bin_dir)
    s.shell()
    s.command('[[ $(command -v ssh) == "$PATH/ssh" ]]')
    args = ("import", "--no-edit", "--ssh", "fixture-host", "--remote-path", f"~/{requested}",
            "--name", "via-ssh")
    # 即使有控制终端，只要 stdin 是管道就必须走 BatchMode。仍等到预览后才输入确认。
    def piped(argv):
        return '{ IFS= read -r line && print -r -- "$line"; } | ' + shlex.join(
            ["kubenav", *argv])

    s.command(piped(args), code=2, replies=((IMPORT, "n"),), absent=(SECRET,))
    s.check(not s.config_files(), "取消 SSH 导入不写受管配置")
    s.command(piped(args), replies=((IMPORT, "y"),), expected=("Saved 1 entries.",), absent=(SECRET,))
    files = s.config_files()
    s.check(len(files) == 1 and all(SECRET.encode() in body and b"tokenFile:" not in body
                                   for body in files.values()), "模拟远端相对凭据引用已解析并内嵌")
    s.command(shlex.join(["kubenav", *args]) + " </dev/null", expected=("No changes to write.",))
    s.command("kubenav import --no-edit --ssh fixture-broken </dev/null", code=1,
              expected=("SSH read failed",), absent=("synthetic stderr to be suppressed",))
    s.check(s.config_files() == files and s.default.readlink() == Path(anchor.name),
            "重复/失败 SSH 导入保留库与之前的默认入口")
    seen = Counter(tuple(json.loads(line)) for line in calls.read_text(encoding="utf-8").splitlines())
    expected = Counter([("fixture-host", path) for path in (directory, *paths)] * 3 +
                       [("fixture-broken", "/root/.kube/")])
    s.check(seen == expected, "模拟 ssh 核对非交互参数、远端路径转义及读取次数")
    foreground_ssh(s, ssh)
    s.check(s.config_files() == files and s.default.readlink() == Path(anchor.name),
            "前台 SSH 取消导入后保留受管配置和默认入口")
    for outcome, code in (("cancel", 2), ("failure", 1), ("success", 0)):
        ssh_streams(s, outcome, code)
        current = s.config_files()
        if outcome == "success":
            s.check(len(current) == len(files) + 1 and files.items() <= current.items() and
                    any(SSH_BODY.encode() in current[key] for key in current.keys() - files.keys()),
                    "成功时仅新增包含合成远端凭据的条目")
        else:
            s.check(current == files, "取消或读取失败不写入条目")
        s.check(s.default.readlink() == Path(anchor.name), "默认入口保持不变")
    check_ssh_markers(s, calls.read_bytes(), "模拟 SSH 调用日志")
    check_ssh_markers(s, Path(s.log.name).read_bytes(), "E2E 日志")


SSH_BODY = "fixture-private-body"
SSH_AUTH_OUT = "fixture-auth-out"
SSH_AUTH_ERR = "fixture-auth-err"
SSH_READ_ERR = "fixture-read-err"


def check_ssh_markers(s, data, channel):
    markers = (SSH_AUTH_OUT, SSH_AUTH_ERR, SSH_READ_ERR, SSH_BODY, SECRET)
    s.check(all(marker.encode() not in data for marker in markers),
            f"{channel} 的认证、读取诊断和远端正文泄露检查")


def foreground_ssh(s, ssh):
    fixture(s.home / "foreground.yaml", "foreground")
    # 只有模拟主连接能改动回显。读取必须复用其控制路径，不允许回退到直连。
    ssh.write_text(f"""#!/bin/sh
set -eu
case "$1" in
  -oForkAfterAuthentication=no) [ "$2" = -V ];;
  -M)
    /bin/stty -echo </dev/tty
    echo {SSH_AUTH_OUT}
    echo {SSH_AUTH_ERR} >&2
    echo auth >> "$HOME/ssh-events"
    echo "$$" > "$HOME/control-pid"
    echo "$5" > "$HOME/control-path"
    : > "$5"
    exec /bin/sleep 30;;
  -F)
    [ "$3" = -S ] && [ "$4" = "$(/bin/cat "$HOME/control-path")" ] && [ -e "$4" ] || exit 10
    if [ "$7" = -O ]; then [ "$8" = check ]; exit; fi
    [ "$7" = -T ] && [ "$9" = fixture-host ] && [ "${{10}}" = "cat < '/foreground'" ] || exit 11
    echo {SSH_READ_ERR} >&2
    /bin/cat "$HOME/foreground.yaml"
    echo read >> "$HOME/ssh-events"
    if [ "${{SSH_OUTCOME:-}}" = failure ]; then exit 255; fi;;
  *) exit 12;;
esac
""", encoding="utf-8")
    serial = s.start("saved_tty=$(/bin/stty -g); kubenav import --no-edit --ssh fixture-host "
                     "--remote-path /foreground; result=$?; "
                     '[[ "$(/bin/stty -g)" == "$saved_tty" ]] && (exit "$result")')
    s.wait("main", IMPORT, command=serial)
    # 只有确认前已恢复回显，才能从终端看到这行拒绝输入。
    s.input("main", "decline-ssh-write")
    s.finish(serial, code=2, expected=("foreground", "decline-ssh-write"), absent=(SECRET,))
    s.check(not Path((s.home / "control-path").read_text().strip()).exists(),
            "前台 SSH 退出后已恢复终端状态并释放控制路径")


def ssh_streams(s, outcome, code):
    from contextlib import ExitStack

    # stdin 和 /dev/tty 仍属于 tmux 前台；两个额外 PTY 只接收应用输出，排除输入回显。
    fixture(s.home / "foreground.yaml", "foreground", auth={"token": SSH_BODY})
    events = s.home / "ssh-events"
    events.write_bytes(b"")
    s.note(f"SSH 双流：{outcome}")
    with ExitStack() as stack:
        streams = {}
        redirects = []
        for fd in (1, 2):
            master, slave = os.openpty()
            stack.callback(os.close, master)
            stack.callback(os.close, slave)
            os.set_blocking(master, False)
            streams[master] = bytearray()
            redirects.append(f"{fd}>{shlex.quote(os.ttyname(slave))}")
        stdout, stderr = streams.values()

        def drain():
            for master, data in streams.items():
                try:
                    while chunk := os.read(master, 8192):
                        data.extend(chunk)
                except BlockingIOError:
                    pass

        # 两端各加一个结束标记，空 stdout 也能证明采集有效。
        serial = s.start(f"saved_tty=$(/bin/stty -g); {{ SSH_OUTCOME={outcome} "
                         "kubenav import --no-edit --ssh fixture-host --remote-path /foreground; "
                         "result=$?; print -rn -- END_OUT; print -rn -- END_ERR >&2; } "
                         + " ".join(redirects) + "; "
                         '[[ "$(/bin/stty -g)" == "$saved_tty" ]] || result=99; (exit "$result")')
        deadline = time.monotonic() + 8
        answered = False
        while time.monotonic() < deadline:
            drain()
            if not answered and outcome != "failure" and IMPORT.encode() in stderr:
                s.input("main", "y" if outcome == "success" else "decline-ssh-write")
                answered = True
            if stdout.endswith(b"END_OUT") and stderr.endswith(b"END_ERR"):
                break
            time.sleep(0.05)
        terminal = s.finish(serial, code=code)
    check_ssh_markers(s, stdout, "stdout")
    check_ssh_markers(s, stderr, "stderr")
    check_ssh_markers(s, terminal.encode(), "控制终端")
    s.check(stdout == b"END_OUT" and stderr.endswith(b"END_ERR") and b"END_OUT" not in stderr,
            "双流独立，应用 stdout 为空")
    s.check(events.read_bytes() == b"auth\nread\n", "认证、读取各一次，子进程已写出诊断和正文")
    if outcome == "failure":
        s.check(b"SSH read failed" in stderr and IMPORT.encode() not in stderr,
                "读取失败经 stderr 报告且不提示写入")
    else:
        s.check(answered and b"foreground" in stderr, "预览和确认经 stderr 输出")
        if outcome == "success":
            s.check(b"Saved 1 entries." in stderr, "stderr 报告保存成功")
        else:
            s.check("decline-ssh-write" in terminal, "确认前已恢复控制终端回显")
    pid = int((s.home / "control-pid").read_text())
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        stopped = True
    else:
        stopped = False
    control = Path((s.home / "control-path").read_text().strip())
    s.check(stopped and not control.parent.exists(), "SSH 控制进程已回收且控制目录已删除")


@scenario
def backup_restore(s):
    pane = s.shell()
    source, marker = exec_fixture(s, "seed.yaml", "archive-context")
    import_file(s, source, "--name", "Seed", "--group", "Core", "--tags", "backup,lab",
                "--description", "archive note")
    import_file(s, fixture(s.root / "other.yaml", "other-context"), "--name", "Other")
    seed = entry_id(s, "Seed")
    s.cli("probe", seed, code=1, expected=("external authentication required",))
    s.cli("use", seed)
    default, files = s.default.readlink(), s.config_files()
    archive = s.root / "backup bundle.tar.gz"
    canceled, recovered = s.root / "canceled", s.root / "restored library"
    corrupt, rejected = s.root / "corrupt.tar.gz", s.root / "rejected"
    command = s.start(("tui",))
    s.wait(pane, "Context library", "2 contexts", screen=True)
    s.keys(pane, "b")
    s.wait(pane, "Backup output path", screen=True)
    s.input(pane, str(archive))
    s.wait(pane, "Private backup saved (unencrypted credentials)", str(archive), screen=True)
    saved = archive.read_bytes()
    s.check(bool(saved) and stat.S_IMODE(archive.stat().st_mode) == 0o600, "备份非空且权限为 0600")
    s.cli("backup", archive, code=1)
    s.check(archive.read_bytes() == saved, "拒绝覆盖同名备份")
    s.cli("restore", "--to", canceled, archive, stdin=b"n\n", code=2, expected=("Entries: 2",))
    s.cli("restore", archive, code=1, expected=("not empty",))
    corrupt.write_bytes(saved[:len(saved) // 2])
    s.cli("restore", "--to", rejected, corrupt, stdin=b"y\n", code=1)
    s.check(not canceled.exists() and not rejected.exists() and s.config_files() == files,
            "取消、损坏和非空库拒绝均不发布或覆盖配置")
    preferences = s.settings.read_bytes()
    for target, accept in ((canceled, False), (recovered, True)):
        s.keys(pane, "r")
        s.wait(pane, "Backup input path", screen=True)
        s.input(pane, str(archive))
        s.wait(pane, "Destination library", screen=True)
        s.input(pane, str(target))
        preview = s.wait(pane, "Restore preview", "Target library:", "Entries: 2",
                         "Probe results are historical", "> Cancel", "[y/N]", screen=True)
        # 只读弹窗内的折行字段；两侧仍可见目录和搜索框边线。
        rows = [row.split("│") for row in preview.splitlines() if row.count("│") >= 2]
        dialog = "\n".join(parts[len(parts) // 2] for parts in rows)
        target_field = dialog.split("Target library:", 1)[1].split("Entries:", 1)[0]
        actual = "".join(target_field.split())
        s.check(actual == "".join(str(target).split()), "TUI 恢复预览显示完整目标配置库路径")
        s.check(not target.exists(), "TUI 恢复预览未发布目标库")
        if accept:
            s.keys(pane, "Down")
        s.keys(pane, "Enter")
        if not accept:
            s.wait(pane, "Cancelled.", "2 contexts", screen=True, missing=("Restore preview",))
            s.check(not target.exists(), "TUI 默认取消后未发布目标库")
    s.wait(pane, "Restored library:", str(recovered), screen=True)
    s.keys(pane, "q")
    s.finish(command)
    env = {"KUBENAV_HOME": str(recovered)}
    s.check(s.config_files(recovered) == files and entry_id(s, "Seed", env) == seed,
            "恢复目录保留 ID 及逐字节相同 YAML")
    s.cli("show", seed, env=env, expected=("archive note", "Core", "backup, lab",
                                         "external authentication required"))
    s.check(s.default.readlink() == default and s.settings.read_bytes() == preferences
            and not (recovered / "config.json").exists() and not marker.exists(),
            "备份恢复不改全局入口或偏好，且未执行认证程序")


@scenario
def previous_v2_protocol(s):
    """0.4.0/0.4.1 的生产源码相同，构建前由 integration.sh 核对。"""
    old = s.previous
    import_file(s, fixture(s.root / "alpha.yaml", "ctx-a"), binary=old)
    s.cli("use", "alpha", binary=old)
    archive = s.root / "previous.tgz"
    s.cli("backup", archive, binary=old)
    saved = s.config_files()
    # 第一次普通打开后旧程序不再能读取原库，先用旧程序捕获全部基线。
    comparisons = []
    for args, code in [
        (("__complete",), 0), (("path", "alpha"), 0),
        (("ls", "-o", "json"), 0), (("ls", "-o", "yaml"), 0),
        (("current", "--prompt"), 0), (("show", "alpha", "-o", "json"), 0),
        (("show", "alpha", "-o", "yaml"), 0),
        (("current", "-o", "json"), 0), (("current", "-o", "yaml"), 0),
        (("show", "absent", "-o", "json"), 1),
        (("run", "alpha", "-n", "other", "--", "kubenav", "current", "--get-namespace"), 0),
    ]:
        # 历史 run 的子命令也用同版二进制。
        historical = (*args[:-3], old, *args[-2:]) if args[0] == "run" else args
        before = s.cli(*historical, binary=old, code=code)
        comparisons.append((args, code, before))
    for args, code, before in comparisons:
        after = s.cli(*args, code=code)
        s.check((before.stdout, before.stderr) == (after.stdout, after.stderr),
                f"{args[0]} 的 0.4 机器输出和诊断流一致")
        if args[0] == "run":
            plain(after, b"other\n", s, "临时命名空间仅作用于子进程")
    migration, = (s.library / "backups").glob("pre-migration-v2-*.tgz")
    rollback = s.root / "rollback"
    s.cli("restore", "--to", rollback, migration, binary=old, stdin=b"y\n")
    s.check(saved == s.config_files(rollback), "旧版在空目录恢复迁前 v1 归档，保留 ID 和 YAML")
    current = s.root / "current.tgz"
    s.cli("backup", current)
    db = s.library / "kswitch.db"
    before_db = db.read_bytes()
    rejected = s.root / "rejected"
    s.cli("ls", binary=old, code=1, expected=("unsupported library database format or version",))
    s.cli("restore", "--to", rejected, current, binary=old, stdin=b"y\n", code=1,
          expected=("unsupported backup format version",))
    s.check(db.read_bytes() == before_db and saved == s.config_files() and not any(rejected.glob("*")),
            "旧版拒绝新库和新版归档，不改活动数据和恢复目标")
    restored = s.root / "restored"
    s.cli("restore", "--to", restored, archive, stdin=b"y\n")
    s.check(saved and saved == s.config_files(restored) == s.config_files(),
            "历史归档恢复后 ID、配置内容及原库一致")
    s.check(entry_id(s, "alpha", {"KUBENAV_HOME": str(restored)}) == entry_id(s, "alpha"),
            "恢复后名称对应相同的稳定 ID")


@scenario
def historical_cli_protocol(s):
    s.shell()
    for label in ("first", "second"):
        import_file(s, fixture(s.root / f"{label}.yaml", f"{label}-context"), binary=s.baseline)
    s.cli("use", "first", binary=s.baseline)
    cases = [
        (("__complete",), 0, None, {}),
        (("current", "--prompt"), 0, None, {}),
        *[(("current","--get-"+key),0,None,{}) for key in ("context","config-name","user","cluster","namespace")],
        (("use", "missing"), 1, None, {}),
        (("rm", "second"), 2, b"n\n", {}),
    ]
    historical = [s.cli(*args,binary=s.baseline,code=code,stdin=stdin,env=env)
                  for args,code,stdin,env in cases]
    first = entry_id(s, "first")
    s.check(entry_id(s, "first", {"KUBENAV_HOME": "", "KSWITCH_HOME": str(s.library)}) == first,
            "当前版通过旧环境变量读取同一个条目")
    before = s.config_files()
    for old,(args, code, stdin, env) in zip(historical,cases):
        new = s.cli(*args, code=code, stdin=stdin, env=env)
        if code == 0:
            s.check(old.stdout == new.stdout and old.stderr == new.stderr == b"",
                    f"旧版和当前版的 {args[0]} 协议逐字节一致")
        else:
            diagnostic = b"cancelled" if code == 2 else b"no matching entries"
            s.check(old.stdout == new.stdout == b"" and diagnostic in old.stderr and
                    diagnostic in new.stderr and b"\x1b" not in new.stderr,
                    f"{args[0]} 的失败或取消不串入机器流，并保留诊断含义")
    s.check(s.config_files() == before and s.default.readlink() == managed(s, first),
            "旧库读取和取消操作不改变条目或原默认")

    # 两个独立的旧库：外部合法编辑与已有空布局均由真实历史二进制产生。
    old = s.root / "old"
    target = s.root / "empty"
    def legacy(root, *args, **kwargs):
        return s.cli(*args, env={"KUBENAV_HOME":str(root)},binary=s.baseline,**kwargs)
    for root in (old,target):
        legacy(root,"import","--no-edit",s.root/"first.yaml",stdin=b"y\n")
    old_env={"KUBENAV_HOME":str(old)}
    legacy(old,"use","first")
    external_env={**old_env,"KUBECONFIG":str(s.root/"second.yaml")}
    path=Path(s.cli("path","first",env=old_env).stdout.decode().strip())
    original=path.read_bytes()
    db_before=(old/"kswitch.db").read_bytes()
    def check_external():
        for flag in ("--prompt","--get-context","--get-config-name","--get-cluster","--get-user","--get-namespace"):
            expected=s.cli("current",flag,binary=s.baseline,env=external_env)
            plain(s.cli("current",flag,env=external_env),expected.stdout,s,"纯外部配置保持旧版协议："+flag)
        s.check((old/"kswitch.db").read_bytes()==db_before and not (old/"backups").exists(),
                "单字段和提示符读取不打开无关旧库或触发迁移")
    check_external()
    path.write_bytes(b"bad: [")
    check_external()
    s.cli("ls",env=old_env,code=1)
    s.check(not list((old/"backups").glob("*.tgz")),"无效配置阻止迁移")
    repair = ("repair", path.stem, "--from", s.root / "first.yaml")
    s.cli(*repair, env=old_env, stdin=b"n\n", code=2, absent=(SECRET,))
    s.check(path.read_bytes() == b"bad: [" and (old / "kswitch.db").read_bytes() == db_before
            and not any((old / "backups").glob("repair-*")), "修复取消保留旧库和损坏原件")
    s.cli(*repair, env=old_env, stdin=b"y\n", absent=(SECRET,))
    rescue, = (old / "backups").glob("repair-*.yaml")
    s.check(rescue.read_bytes() == b"bad: [" and path.read_bytes() == original
            and not any((old / "backups").glob("*.tgz")), "修复原位保存损坏原件，不提前迁移")
    legacy(old, "ls", absent=(SECRET,))
    path.write_bytes(original+b"\n# external edit\n")
    s.cli("ls",env=old_env)
    archive,=(old/"backups").glob("*.tgz")
    restored=s.root/"downgrade"
    legacy(restored,"restore",archive,stdin=b"y\n")
    s.check((restored/"configs"/path.name).read_bytes()==path.read_bytes(),
            "旧版可恢复合法编辑后的迁移备份")
    legacy(target,"rm","first",stdin=b"y\n")
    before_db=(target/"kswitch.db").read_bytes()
    s.cli("restore",archive,"--to",target,stdin=b"n\n",code=2)
    s.check((target/"kswitch.db").read_bytes()==before_db and not (target/"backups").exists(),
            "取消恢复不升级空旧库")
    s.cli("restore",archive,"--to",target,stdin=b"y\n")
    retained,=(target/"backups").glob("*.tgz")
    saved=retained.read_bytes()
    target_env={"KUBENAV_HOME":str(target)}
    s.cli("rm","first",env=target_env,stdin=b"y\n")
    s.cli("restore",archive,"--to",target,stdin=b"y\n")
    s.check(retained.read_bytes()==saved and (target/"configs"/path.name).read_bytes()==path.read_bytes(),
            "空 v1 和已有备份的空 v3 均可恢复，历史备份原样保留")
