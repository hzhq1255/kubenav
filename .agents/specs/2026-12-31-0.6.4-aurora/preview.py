"""Aurora 视觉试验。只读取键盘和窗口尺寸，所有状态均在内存中。"""
import os
import select
import sys
import termios
import time
import tty
import unicodedata


ROWS = [
    ("dev-shanghai", "default", "研发", "可用", "v1.31.2"),
    ("prod-hangzhou", "payment", "生产", "可用", "v1.32.0"),
    ("prod-beijing", "platform", "生产", "超时", "v1.31.6"),
    ("staging-shenzhen", "gateway", "预发", "未探测", "—"),
    ("dev-chengdu", "observability", "研发", "可用", "v1.30.8"),
    ("prod-上海金融核心集群-01", "ledger", "生产", "可用", "v1.32.1"),
    ("prod-上海金融核心集群-02", "audit", "生产", "认证失败", "v1.32.1"),
    ("lab-singapore", "ml-training", "实验", "未探测", "—"),
    ("edge-hongkong", "ingress", "边缘", "可用", "v1.31.1"),
    ("dev-nanjing", "search", "研发", "可用", "v1.31.4"),
    ("test-wuhan", "checkout", "测试", "超时", "v1.30.2"),
    ("prod-guangzhou", "orders", "生产", "可用", "v1.32.0"),
]
MODE = sys.argv[1] if len(sys.argv) > 1 else "use"
TUI = MODE == "tui"
PLAIN = "NO_COLOR" in os.environ
VIOLET, BLUE, CYAN, GREEN, AMBER, RED, MUTED = 141, 75, 81, 78, 215, 210, 245
STATUS = {"可用": GREEN, "未探测": MUTED, "超时": AMBER, "认证失败": RED}
MENU = [("u", "切换环境"), ("↵", "查看详情"), ("p", "探测当前"), ("P", "探测全部")]


def width(text):
    return sum(2 if unicodedata.east_asian_width(c) in "WF" else 1 for c in text)


def fit(text, size):
    if width(text) > size:
        tail = text[-3:] if size >= 10 else ""
        while text and width(text + "…" + tail) > size:
            text = text[:-1]
        text += "…" + tail
    return text + " " * max(0, size - width(text))


def ink(text, color=None, bold=False, bg=None):
    if PLAIN:
        return text
    codes = ["1" if bold else "22"]
    if color:
        codes.append(f"38;5;{color}")
    if bg:
        codes.append(f"48;5;{bg}")
    return "\033[" + ";".join(codes) + "m" + text + "\033[0m"


def paint_match(text, query, selected):
    color, bg = (231, 24) if selected else (None, None)
    pos = text.lower().find(query.lower())
    if not query or pos == -1:
        return ink(text, color, selected, bg)
    end = pos + len(query)
    return (ink(text[:pos], color, selected, bg) + ink(text[pos:end], 228, True, bg or 24)
            + ink(text[end:], color, selected, bg))


def line(n):
    colors = [141, 105, 69, 75, 81, 80, 79]
    return "".join(ink("━" * ((i + 1) * n // 7 - i * n // 7), c) for i, c in enumerate(colors))


def keys(items, n):
    parts = []
    for key, label in items:
        size = width(key + label) + 5
        if size > n:
            break
        parts.append(ink(f" {key} ", 231, True, 60) + " " + label + "  ")
        n -= size
    return "".join(parts)


class Preview:
    def __init__(self):
        self.current, self.focus = 0, 1
        self.query = self.old = self.note = ""
        self.search = self.detail = self.help = False
        self.menu = None
        self.checked = set()
        self.jobs = []
        self.done = 0
        self.running = False
        self.page = 1
        if MODE == "probe":
            self.start(True)

    def matches(self):
        return [i for i, r in enumerate(ROWS) if self.query.lower() in " ".join(r[:3]).lower()]

    def start(self, all_rows):
        self.jobs = list(range(len(ROWS))) if all_rows else [self.focus]
        self.running, self.done, self.started = True, 0, time.monotonic()
        self.note = ""

    def progress(self, n, h):
        elapsed = time.monotonic() - self.started
        if self.running:
            self.done = min(len(self.jobs), int(elapsed / 1.25))
            self.running = self.done < len(self.jobs)
        total = len(self.jobs)
        size = min(46, n - 13)
        filled = size * self.done // total
        label = self.note or "探测完成"
        if self.running:
            spin = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"[int(elapsed * 10) % 10]
            label = f"{spin} 正在探测  {ROWS[self.jobs[self.done]][0]}"
        out = [ink(fit(label, n), CYAN, True), "",
               ink("━" * filled, GREEN) + ink("─" * (size - filled), MUTED)
               + f"  {self.done:2}/{total}  ", ""]
        for i in self.jobs[max(0, self.done - max(1, h - 5)):self.done]:
            name, _, _, state, _ = ROWS[i]
            if state == "未探测":
                state = "可用"
            out.append("  " + fit(name, min(40, n - 14)) + ink(state, STATUS[state]))
        return out

    def draw(self, w, h):
        if w < 36 or h < 12:
            return ["请放大终端至 36 × 12 · Esc 退出"]
        n = min(118, w - 4)
        pad = " " * ((w - n) // 2)
        title = {"tui": "管理台", "use": "切换环境", "probe": "批量探测"}[MODE]
        brand = "◆ KubeNav"
        badge = "模拟 · 0.6.4" if w >= 42 else "模拟"
        left = brand + "  /  " + title
        header = (ink(brand, VIOLET, True) + "  /  " + ink(title, None, True)
                  + " " * max(1, n - width(left + badge)) + ink(badge, CYAN))
        out = [header, line(n)]
        if self.jobs:
            out += self.progress(n, h - 5)
            footer = [("Esc", "取消")] if self.running else [("P", "重播"), ("Esc", "返回" if TUI else "退出")]
        elif self.help or self.detail:
            name, ns, group, state, version = ROWS[self.focus]
            if self.help:
                out += ["", ink("快捷键 · 仅模拟操作", VIOLET, True),
                        "↑ ↓  移动    PgUp / PgDn  翻页", "/  搜索      Ctrl-U  清空",
                        "u  切换      P  探测全部" if TUI else "Enter  切换   Tab  详情",
                        "*  全局默认  >  键盘焦点"]
            else:
                out += [ink(fit(name, n), CYAN, True)]
                for key, val in [("命名空间", ns), ("分组", group), ("状态", state),
                                 ("版本", version), ("API", f"https://api-{self.focus+1:02}.example.invalid")]:
                    out.append(ink(fit(key, 12), BLUE) + fit(val, n - 12))
            footer = [("Esc", "返回")]
        else:
            ids = self.matches()
            wide = TUI and w >= 112
            if not wide:
                self.menu = None
            side = 20 if wide else 0
            body = n - side
            scope = ("u: 全局" if TUI else "全局默认") + "  * " + ROWS[self.current][0]
            count = f"{len(ids)} / {len(ROWS)}"
            out.append(ink(fit(scope, n - len(count) - 1), GREEN) + " " + ink(count, VIOLET, True))
            prompt = self.query + ("▏" if self.search else "") or "搜索名称、分组、命名空间"
            out.append(ink("╭─" + "─" * (n - 4) + "─╮", BLUE))
            out.append(ink("│ / ", CYAN, True) + fit(prompt, n - 6) + ink(" │", BLUE))
            out.append(ink("╰" + "─" * (n - 2) + "╯", BLUE))
            ns_w, group_w = (19 if body >= 71 else 13 if body >= 48 else 0), (12 if body >= 68 else 0)
            host_w = 25 if body >= 96 else 0
            version_w = 12 if body >= 110 else 0
            name_w = body - ns_w - group_w - host_w - version_w - 17
            def sidebar(j):
                if not wide:
                    return ""
                if j >= len(MENU):
                    return " " * 17 + ink("│  ", MUTED)
                key, text = MENU[j]
                return ink(fit(f" {key}  {text}", 16), 231 if self.menu == j else BLUE,
                           True, 60 if self.menu == j else None) + ink(" │  ", MUTED)
            cols = " " * 7 + fit("环境名称", name_w)
            if ns_w:
                cols += fit("命名空间", ns_w)
            if group_w:
                cols += fit("分组", group_w)
            if host_w:
                cols += fit("API 主机", host_w)
            if version_w:
                cols += fit("版本", version_w)
            out.append(ink((" 操作            │  " if wide else "") + cols + "历史状态", MUTED, True))
            summary = 4 if h >= 21 else 2 if h >= 16 else 0
            self.page = max(1, h - len(out) - summary - 3)
            pos = ids.index(self.focus) if self.focus in ids else 0
            start = max(0, min(pos - self.page // 2, len(ids) - self.page))
            visible = ids[start:start+self.page]
            for j in range(self.page):
                row = sidebar(j)
                if j < len(visible):
                    i = visible[j]
                    name, ns, group, state, version = ROWS[i]
                    on = i == self.focus
                    bg = 24 if on else None
                    row += ink("▌> " if on else "   ", CYAN, True, bg)
                    row += ink("* " if i == self.current else "  ", GREEN, True, bg)
                    row += ink("✓ " if i in self.checked else "  ", AMBER, True, bg)
                    row += paint_match(fit(name, name_w - 1) + " ", self.query, on)
                    if ns_w:
                        row += ink(fit(ns, ns_w - 1) + " ", 159 if on else CYAN, False, bg)
                    if group_w:
                        row += ink(fit(group, group_w), 225 if on else VIOLET, False, bg)
                    if host_w:
                        row += ink(fit(f"api-{i+1:02}.example.invalid", host_w), 153 if on else MUTED, False, bg)
                    if version_w:
                        row += ink(fit(version, version_w), 231 if on else None, False, bg)
                    row += ink(fit(state, 10), 195 if on and state == "未探测" else STATUS[state], True, bg)
                elif not ids and j == 0:
                    row += ink("没有匹配项 · Ctrl-U 清空", AMBER)
                out.append(row)
            if summary:
                out.append(ink("─" * n, MUTED))
                name, ns, group, state, version = ROWS[self.focus]
                out.append(ink(fit(f"◇ {name}   /   {ns}", n), CYAN, True) if ids else "")
                if summary == 4:
                    out += [fit(f"  https://api-{self.focus+1:02}.example.invalid   ·   {group}   ·   {version}", n) if ids else "", ""]
            if self.search:
                footer = [("↵", "确认" if TUI else "切换"), ("^U", "清空"), ("Esc", "取消")]
            elif TUI:
                footer = [("u", "切换"), ("↵", "详情"), ("q", "退出"), ("/", "搜索"), ("P", "探测"), ("x", "清除"), ("?", "帮助")]
            else:
                footer = [("↵", "切换"), ("Tab", "详情"), ("Esc", "退出"), ("↑↓", "移动"), ("/", "搜索"), ("?", "帮助")]
        out += [""] * max(0, h - len(out) - 3)
        out += [ink(fit(self.note, n), GREEN) if self.note else ink("─" * n, MUTED), keys(footer, n)]
        return [pad + s for s in out]

    def key(self, k):
        if self.jobs:
            if k == "P" and not self.running:
                self.start(True)
            elif k in ("\x1b", "q", "\x03", "\r"):
                if self.running:
                    self.running = False
                    self.note = f"已取消 · 完成 {self.done}/{len(self.jobs)}"
                elif MODE == "probe":
                    return False
                else:
                    self.jobs, self.note = [], ""
            return True
        if self.detail or self.help:
            if k in ("\x1b", "\x03", "\r", "\t", "?", "q"):
                self.help = self.detail = False
            return True
        ids = self.matches()
        self.note = ""
        if k in ("\x1b", "\x03"):
            if TUI and self.search:
                self.query, self.search = self.old, False
            else:
                return False
        elif TUI and k in ("\t", "\x1b[D", "\x1b[C"):
            self.menu = 0 if self.menu is None else None
        elif k in ("\x1b[A", "\x1b[B", "\x1b[5~", "\x1b[6~"):
            delta = {"\x1b[A": -1, "\x1b[B": 1, "\x1b[5~": -self.page, "\x1b[6~": self.page}[k]
            if self.menu is not None:
                self.menu = (self.menu + delta) % len(MENU)
            elif ids:
                self.focus = ids[max(0, min(len(ids)-1, ids.index(self.focus) + delta))]
        elif k == "\x15" or (TUI and not self.search and k == "x"):
            self.query = ""
        elif k == "\x7f":
            self.query = self.query[:-1]
        elif k == "/" and not self.search:
            self.old, self.search, self.menu = self.query, True, None
        elif TUI and k == "\r" and self.search:
            self.search = False
        elif k == "\r" and self.menu is not None:
            action = MENU[self.menu][0]
            self.menu = None
            return self.key("\r" if action == "↵" else action)
        elif k == "?" and not self.search:
            self.help = True
        elif k == "\t" or (TUI and k == "\r"):
            self.detail = bool(ids)
        elif (not TUI and k == "\r") or (TUI and not self.search and k == "u"):
            if ids:
                self.current = self.focus
                self.note = "✓ 模拟切换至 " + ROWS[self.current][0]
                self.search = False
        elif TUI and not self.search:
            if k == "q":
                return False
            if k in ("p", "P") and ids:
                self.start(k == "P")
            if k == " " and ids:
                self.checked ^= {self.focus}
        elif k.isprintable():
            self.search = True
            self.query += k
        ids = self.matches()
        if ids and self.focus not in ids:
            self.focus = ids[0]
        return True


def read_key():
    b = os.read(0, 1)
    if b == b"\x1b" and select.select([0], [], [], .035)[0]:
        b += os.read(0, 1)
        while len(b) < 8 and select.select([0], [], [], .02)[0]:
            b += os.read(0, 1)
            if b[-1] >= 64:
                break
    elif b and b[0] >= 192:
        for _ in range(1 + (b[0] >= 224) + (b[0] >= 240)):
            b += os.read(0, 1)
    return b.decode(errors="replace").replace("\x1bO", "\x1b[")


def run():
    app = Preview()
    old = termios.tcgetattr(0)
    last, previous = [], None
    try:
        tty.setraw(0)
        print("\033[?1049h\033[?25l", end="")
        while True:
            size = os.get_terminal_size()
            if previous != size:
                last, previous = [], size
                print("\033[2J", end="")
            rows = app.draw(*size)
            for i in range(max(len(last), len(rows))):
                text = rows[i] if i < len(rows) else ""
                if i >= len(last) or text != last[i]:
                    print(f"\033[{i+1};1H\033[2K{text}", end="")
            sys.stdout.flush()
            last = rows
            if select.select([0], [], [], .09 if app.running else .4)[0]:
                k = read_key()
                if not k or k == "\x04":
                    break
                if size.columns < 36 or size.lines < 12:
                    if k in ("q", "\x1b", "\x03"):
                        break
                elif not app.key(k):
                    break
    finally:
        termios.tcsetattr(0, termios.TCSADRAIN, old)
        print("\033[0m\033[?25h\033[?1049l", end="", flush=True)


if __name__ == "__main__":
    run()
