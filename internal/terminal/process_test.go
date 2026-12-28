package terminal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"sigs.k8s.io/yaml"
)

type failedAttachment struct {
	activation.Runtime
	failure error
}

func (r failedAttachment) Attach(activation.SessionCopy, int) error { return r.failure }

// 只暴露 Write，避免子进程的 stderr 复制协程用 ReadFrom 直接占用提示缓冲区。
type shellPrompt struct {
	io.Writer
	width int
}

func (p shellPrompt) isTTY() bool           { return true }
func (p shellPrompt) CLIColorEnabled() bool { return true }
func (p shellPrompt) TerminalWidth() int    { return p.width }

func unsetShellMarker(t *testing.T) {
	t.Helper()
	t.Setenv("KUBENAV_SESSION", "") // 测试结束时恢复宿主原值和存在位。
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
}

func readShellMask(t *testing.T) shellSignalMask {
	t.Helper()
	var mask shellSignalMask
	if err := shellThreadMask(shellBlock, nil, &mask); err != nil {
		t.Fatal(err)
	}
	return mask
}

type maskRecorder struct {
	mask shellSignalMask
	err  error
	fail bool
}

func (w *maskRecorder) Write(p []byte) (int, error) {
	w.err = shellThreadMask(shellBlock, nil, &w.mask)
	if w.fail {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestShellPromptThreadMask(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	original := readShellMask(t)
	defer func() {
		if err := shellThreadMask(shellSetMask, &original, nil); err != nil {
			t.Fatal(err)
		}
	}()
	var signal shellSignalMask
	signal.blockTTOU()
	if err := shellThreadMask(shellUnblock, &signal, nil); err != nil {
		t.Fatal(err)
	}
	unblocked := readShellMask(t)
	blocked := unblocked
	blocked.blockTTOU()
	for _, before := range []shellSignalMask{unblocked, blocked} {
		if err := shellThreadMask(shellSetMask, &before, nil); err != nil || readShellMask(t) != before {
			t.Fatalf("设置线程掩码失败：%v", err)
		}
		for _, fail := range []bool{false, true} {
			w := &maskRecorder{fail: fail}
			a := app{console: console.Console{Out: w}}
			a.writeShellPrompt(func(u view.UI) { u.Note("test", presentation.Plain) })
			if w.err != nil || w.mask != blocked {
				t.Errorf("写入时未单独屏蔽 SIGTTOU：%v %v", w.mask, w.err)
			}
			if got := readShellMask(t); got != before {
				t.Fatalf("写入后线程掩码未恢复：%v，预期 %v", got, before)
			}
		}
	}
}

func TestShellPromptSkipsUnknownTerminalState(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	a := app{terminal: true, console: console.Console{Out: w}}
	if a.interactiveShell("session") {
		t.Error("无法确认前台进程组时启用了会话提示")
	}
	// 即使启动时允许提示，写入前已无法读取终端状态也应跳过。
	a.writeShellPrompt(func(u view.UI) { u.Note("unexpected", presentation.Plain) })
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || len(got) != 0 {
		t.Fatalf("终端状态未知时写入了提示：%q %v", got, err)
	}
}

func TestShellFeedback(t *testing.T) {
	unsetShellMarker(t)
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	allowTerminalColor(t)
	name := strings.Repeat("研发e\u0301", 12)
	path := filepath.Join(env.home, "dev.yaml")
	put(t, path, strings.Replace(config("https://dev.invalid", "synthetic"), ", namespace: team", "", 1))
	invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	id := entries(t, env.store)[0].ID
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				a := testApp(env, lang)
				var out, diag bytes.Buffer
				a.terminal, a.out, a.console.Out = true, &out, shellPrompt{&diag, width}
				draw := func() string {
					diag.Reset()
					if err := a.launch("session", activation.SwitchTarget{ID: id}, "", []string{"/bin/sh", "-c", `test -s "$KUBECONFIG" && test -n "$KUBENAV_SESSION"`}); err != nil {
						t.Fatal(err)
					}
					return diag.String()
				}
				styled := draw()
				plain := view.StripStyle(styled)
				want := []string{"Entered isolated shell", name, "Namespace", "default (implicit)", "only this copy", "exit", "Returned to the parent shell."}
				if lang == locale.SimplifiedChinese {
					want = []string{"已进入独立会话", name, "命名空间", "default（隐式）", "只修改当前副本", "exit", "已返回父终端。"}
				}
				rest := withoutWhitespace(plain)
				for _, part := range want {
					var ok bool
					if _, rest, ok = strings.Cut(rest, withoutWhitespace(part)); !ok {
						t.Fatalf("缺少 %q：%q", part, plain)
					}
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width {
						t.Fatalf("提示超宽：%q", line)
					}
				}
				t.Setenv("NO_COLOR", "")
				if got := draw(); styled == plain || got != plain {
					t.Fatalf("NO_COLOR：%q", got)
				}
				allowTerminalColor(t)
				t.Setenv("TERM", "dumb")
				if got := draw(); got != plain || out.Len() != 0 {
					t.Fatalf("TERM=dumb：%q，stdout=%q", got, out.String())
				}
			})
		}
	}
}

func TestShellLaunchLifecycle(t *testing.T) {
	unsetShellMarker(t)
	env, _, _ := importListFixtures(t)
	t.Setenv("TMPDIR", env.home)
	t.Setenv("NO_COLOR", "1")
	invoke(t, "", "use", "Alpha")
	a := testApp(env, locale.English)
	id, err := a.exact("Beta")
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	a.terminal, a.out, a.console.Out = true, &out, shellPrompt{&diag, 80}
	config, configSet := os.LookupEnv("KUBECONFIG")
	marker, markerSet := os.LookupEnv("KUBENAV_SESSION")
	for _, tc := range []struct {
		command string
		status  childStatus
	}{
		{"exit 0", 0}, {"exit 37", 37}, {"kill -TERM $$", 143},
	} {
		out.Reset()
		diag.Reset()
		err := a.launch("session", activation.SwitchTarget{ID: id}, "local", []string{"/bin/sh", "-c", `printf %s "$KUBECONFIG"; ` + tc.command})
		if tc.status == 0 && err != nil || tc.status != 0 && !errors.Is(err, tc.status) {
			t.Fatalf("%s: %v", tc.command, err)
		}
		if got := diag.String(); !strings.HasPrefix(got, "Entered isolated shell: Beta\n  Namespace: local\n") || !strings.HasSuffix(got, "Returned to the parent shell.\n") {
			t.Fatalf("会话提示：%q", got)
		}
		if _, err := os.Stat(out.String()); !os.IsNotExist(err) || !strings.HasPrefix(out.String(), filepath.Join(env.home, "kubenav-")) {
			t.Fatalf("副本异常：%q %v", out.String(), err)
		}
		if got, set := os.LookupEnv("KUBECONFIG"); got != config || set != configSet {
			t.Fatal("父环境 KUBECONFIG 已改变")
		}
		if got, set := os.LookupEnv("KUBENAV_SESSION"); got != marker || set != markerSet {
			t.Fatal("父环境 KUBENAV_SESSION 已改变")
		}
	}
	for _, tc := range []struct {
		scope    string
		inputTTY bool
		prompt   io.Writer
	}{
		{"run", true, shellPrompt{&diag, 80}},
		{"session", false, shellPrompt{&diag, 80}},
		{"session", true, &diag},
	} {
		out.Reset()
		diag.Reset()
		a.terminal, a.console.Out = tc.inputTTY, tc.prompt
		if err := a.launch(tc.scope, activation.SwitchTarget{ID: id}, "", []string{"/bin/sh", "-c", `printf output; printf diagnostic >&2`}); err != nil || out.String() != "output" || diag.String() != "diagnostic" {
			t.Fatalf("%s: %v stdout=%q stderr=%q", tc.scope, err, out.String(), diag.String())
		}
	}
	a.terminal, a.console.Out = true, shellPrompt{&diag, 80}
	diag.Reset()
	if err := a.launch("session", activation.SwitchTarget{ID: id}, "", []string{filepath.Join(env.home, "missing")}); err == nil || diag.Len() != 0 {
		t.Fatalf("启动失败：%v %q", err, diag.String())
	}
	failure := errors.New("owner update failed")
	a.runtime = failedAttachment{a.runtime, failure}
	if err := a.launch("session", activation.SwitchTarget{ID: id}, "", []string{"/bin/sleep", "10"}); !errors.Is(err, failure) || diag.Len() != 0 {
		t.Fatalf("登记失败：%v %q", err, diag.String())
	}
	if files, err := filepath.Glob(filepath.Join(env.home, "kubenav-*")); err != nil || len(files) > 0 {
		t.Fatalf("副本未清理：%v %v", files, err)
	}
}

func TestShellReturnBeforeCleanupFailure(t *testing.T) {
	unsetShellMarker(t)
	env, _, _ := importListFixtures(t)
	t.Setenv("TMPDIR", env.home)
	t.Setenv("NO_COLOR", "")
	a := testApp(env, locale.English)
	id, err := a.exact("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{0, 37} {
		var diag bytes.Buffer
		a.terminal, a.console.Out = true, shellPrompt{&diag, 80}
		err := a.launch("session", activation.SwitchTarget{ID: id}, "", []string{"/bin/sh", "-ec", `
			printf foreign > "$KUBECONFIG.other"
			mv "$KUBECONFIG.other" "$KUBECONFIG"
			exit "$1"`, "sh", fmt.Sprint(status)})
		if !strings.Contains(diag.String(), "Namespace: alpha-ns") {
			t.Fatal(diag.String())
		}
		if status == 0 {
			if err == nil || !strings.HasPrefix(err.Error(), "Session cleanup failed:") || !strings.HasSuffix(diag.String(), "Returned to the parent shell.\n") {
				t.Fatalf("清理错误：%v %q", err, diag.String())
			}
		} else if !errors.Is(err, childStatus(status)) || !strings.HasSuffix(diag.String(), "Returned to the parent shell.\nSession cleanup failed\n") {
			t.Fatalf("退出状态或清理提示异常：%v %q", err, diag.String())
		}
	}
}

func TestShellSwitchInPlace(t *testing.T) {
	unsetShellMarker(t)
	env, _, _ := importListFixtures(t)
	t.Setenv("TMPDIR", env.home)
	parent := testApp(env, locale.English)
	id, err := parent.exact("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	l, err := parent.runtime.Open("session", activation.SwitchTarget{ID: id}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := parent.runtime.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBECONFIG", l.Path)
	t.Setenv("KUBENAV_SESSION", l.ID)
	a := testApp(env, locale.English)
	var out, diag bytes.Buffer
	a.terminal, a.out, a.console.Out = true, &out, shellPrompt{&diag, 80}
	if err := a.launch("session", activation.SwitchTarget{ID: id}, "local", nil); err != nil || out.String() != "Switched session: "+id+"\n" || diag.Len() != 0 {
		t.Fatalf("原地切换：%v %q %q", err, out.String(), diag.String())
	}
}

func TestChildLaunchFailuresAndCleanup(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	source := filepath.Join(env.home, "prod.yaml")
	put(t, source, config("https://prod.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", source)
	id := entries(t, env.store)[0].ID
	a := testApp(env, locale.English)
	failure := errors.New("owner update failed")
	a.runtime = failedAttachment{a.runtime, failure}
	if err := a.launch("run", activation.SwitchTarget{ID: id}, "", []string{"/bin/sleep", "10"}); !errors.Is(err, failure) {
		t.Fatalf("unexpected attach error: %v", err)
	}
	for _, args := range [][]string{
		{"shell", "prod", "--shell", ""}, {"shell", "prod", "extra"}, {"shell", "missing"},
		{"run", "prod", "-n", "Bad_Name", "--", "true"}, {"run", "prod", "--", filepath.Join(env.home, "missing")},
		{"path", "one", "two"},
	} {
		if _, err := attempt("", args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if files, err := filepath.Glob(filepath.Join(env.home, "kubenav-*")); err != nil || len(files) > 0 {
		t.Fatalf("leaked copy: %v %v", files, err)
	}
	if got := invoke(t, "", "run", id, "--", "printf", "%s", "--help"); got != "--help" {
		t.Fatalf("child arguments: %q", got)
	}
	for _, status := range []int{0, 37} {
		var out, diag bytes.Buffer
		code := Execute([]string{"run", "prod", "--", "/bin/sh", "-ec", `
			printf '%s' "$KUBECONFIG"
			printf 'foreign' > "$KUBECONFIG.other"
			mv "$KUBECONFIG.other" "$KUBECONFIG"
			exit "$1"`, "sh", fmt.Sprint(status)}, strings.NewReader(""), &out, &diag)
		data, err := os.ReadFile(out.String())
		if err != nil || string(data) != "foreign" || code != max(status, 1) || diag.Len() == 0 {
			t.Fatalf("cleanup lost status or replacement: %d %v %s", code, err, diag.String())
		}
	}
}

func TestShellSelectionPreservesPipeAndRunRejectsMissingTarget(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	path := filepath.Join(env.home, "echo.yaml")
	put(t, path, config("https://echo.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", path)
	for _, selection := range []string{"", "1\n", "/echo\n1\n"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.WriteString(selection + "exit 37\n"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		args := []string{"shell", "--shell", "/bin/sh"}
		if selection == "" {
			args = append(args, "echo")
		}
		var out, diag bytes.Buffer
		code := Execute(args, r, &out, &diag)
		r.Close()
		if code != 37 {
			t.Errorf("selection %q: exit %d, %s", selection, code, diag.String())
		}
	}
	for _, target := range []string{"echo", entries(t, env.store)[0].ID} {
		var out, diag bytes.Buffer
		in := strings.NewReader("preserved")
		code := Execute([]string{"run", "--", target, "--", "printf", "CHILD_STARTED"}, in, &out, &diag)
		if code != 1 || out.Len() != 0 || diag.Len() == 0 || in.Len() != len("preserved") {
			t.Errorf("ambiguous target %q: %d %q", target, code, out.String())
		}
	}
	other := filepath.Join(env.home, "other.yaml")
	put(t, other, config("https://other.invalid", "other"))
	invoke(t, "y\n", "import", "--no-edit", "--name=-other", other)
	if got := invoke(t, "", "run", "--", "-other", "--", "printf", "%s", "--help"); got != "--help" {
		t.Fatalf("escaped target: %q", got)
	}
}

func TestIsolatedRunAndMachineResults(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	source := filepath.Join(env.home, "dev.yaml")
	put(t, source, config("https://dev.example.invalid", "sensitive-example"))
	invoke(t, "y\n", "import", source, "--no-edit", "--name", "dev")
	invoke(t, "", "use", "dev")
	path := strings.TrimSuffix(invoke(t, "", "path", "dev"), "\n")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	var item map[string]any
	if err := json.Unmarshal([]byte(invoke(t, "", "ls", "dev", "-o", "json")), &rows); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(invoke(t, "", "show", "dev", "-o", "yaml")), &item); err != nil || len(rows) != 1 || !reflect.DeepEqual(item, rows[0]) {
		t.Fatalf("show differs from list: %v", err)
	}
	for _, args := range [][]string{{"run", "de", "--", "echo", "unexpected"}, {"run", "--", "echo"}, {"show", "de", "-o", "json"}, {"show", "-o", "yaml"}, {"path", "de"}, {"current", "--prompt", "-o", "json"}} {
		var out, diag bytes.Buffer
		input := strings.NewReader("preserve")
		if Execute(args, input, &out, &diag) != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 8 {
			t.Fatalf("invalid request: %q", args)
		}
	}
	var out, diag bytes.Buffer
	status := Execute([]string{"run", "dev", "-n", "temporary", "--", "/bin/sh", "-c", `printf '%s\n' "$KUBECONFIG"; cat; printf '%s' "$1" >&2; exit 37`, "sh", "--help"}, strings.NewReader("input"), &out, &diag)
	temp, body, _ := strings.Cut(out.String(), "\n")
	if status != 37 || body != "input" || diag.String() != "--help" || temp == path {
		t.Fatalf("child streams/status: %d %q", status, diag.String())
	}
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatal("copy leaked")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("managed file changed")
	}
	t.Setenv("KUBECONFIG", "relative path:other")
	if got := invoke(t, "", "path"); got != "relative path:other\n" {
		t.Fatal(got)
	}
}
