package terminal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/rivo/tview"
)

func testApp(env sandbox, lang locale.Language) app {
	a := newApp(env.home, env.store)
	a.lang = lang
	return a
}

func TestTUIInputLabelUsesTerminalBackground(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	for _, plain := range []bool{false, true} {
		u := terminalUI{theme: tuiTheme{plain: plain}}
		for _, width := range []int{60, 80, 120} {
			screen.SetSize(width, 2)
			for _, label := range []string{"  名称：", "> Tags (comma-separated): "} {
				field := u.textField(label, "demo")
				field.SetRect(0, 0, width, 1)
				field.Draw(screen)
				x := 0
				for _, want := range label {
					r, _, style, size := screen.GetContent(x, 0)
					fg, bg, _ := style.Decompose()
					if r != want || bg != tcell.ColorDefault || fg != u.theme.color(presentation.Focus) {
						t.Fatalf("标签 %q 第 %d 格 %q (宽度 %d, plain=%t)：前景 %v，背景 %v", label, x, r, width, plain, fg, bg)
					}
					x += max(1, size)
				}
			}
		}
	}
}

func TestTUISwitchReportsOverride(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".example.invalid", name))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	t.Setenv("KUBECONFIG", strings.TrimSpace(invoke(t, "", "path", "Alpha")))
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect(">   Alpha")
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("Switched global default: Beta", "KUBECONFIG still overrides", "zsh shortcut", "--unset")
	d.forbid("kn --unset", "kn -e")
	d.press(tcell.KeyEscape)
	quit()
	if got := invoke(t, "", "current", "--get-config-name"); got != "Alpha\n" {
		t.Fatal(got)
	}
}

func TestTUISwitchScopeAndMissingMarker(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".example.invalid", name))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	invoke(t, "", "use", "Alpha")
	a := testApp(env, locale.English)
	id, err := a.exact("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.runtime.Open("session", activation.SwitchTarget{ID: id}, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.runtime.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBECONFIG", l.Path)
	t.Setenv("KUBENAV_SESSION", l.ID)
	d, quit := startTestUI(t, testApp(env, locale.English))
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("u: session", "Global default: Alpha")
	}
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("Switched session: Beta")
	quit()
	if got := invoke(t, "", "current", "--get-config-name"); got != "Beta\n" {
		t.Fatal(got)
	}
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
	d, quit = startTestUI(t, testApp(env, locale.SimplifiedChinese))
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("u: 禁止切换")
	}
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("KUBECONFIG")
	d.press(tcell.KeyEscape)
	quit()
	if a.environment.DefaultID() != id {
		t.Fatal("changed global default")
	}
}

type uiDriver struct {
	t      *testing.T
	ui     *terminalUI
	screen tcell.SimulationScreen
}

func startTestUI(t *testing.T, a app) (uiDriver, func()) {
	t.Helper()
	ui, err := newTerminalUI(a.tuiBackend())
	if err != nil {
		t.Fatal(err)
	}
	sim := tcell.NewSimulationScreen("UTF-8")
	ui.screen.SetScreen(sim)
	sim.SetSize(120, 34)
	finished := make(chan error, 1)
	go func() { finished <- ui.screen.Run() }()
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			ui.screen.Stop()
			<-finished
		}
	})
	quit := func() {
		t.Helper()
		ui.screen.QueueEvent(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
		err := <-finished
		stopped = true
		if err != nil {
			t.Fatal(err)
		}
	}
	return uiDriver{t, ui, sim}, quit
}

func (d uiDriver) press(keys ...tcell.Key) {
	d.t.Helper()
	for _, key := range keys {
		d.post(tcell.NewEventKey(key, 0, tcell.ModNone))
	}
}

func (d uiDriver) typeText(text string) {
	d.t.Helper()
	for _, r := range text {
		d.post(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

func (d uiDriver) post(event tcell.Event) {
	d.t.Helper()
	d.ui.screen.QueueEvent(event)
}

func (d uiDriver) dismissIfDialog() {
	d.t.Helper()
	var showing bool
	d.ui.screen.QueueUpdate(func() { showing = d.ui.dialogKey != nil })
	if showing {
		d.press(tcell.KeyEscape)
	}
}

func (d uiDriver) resize(width, height int) {
	d.t.Helper()
	d.ui.screen.QueueUpdateDraw(func() { d.screen.SetSize(width, height) })
}

func (d uiDriver) snapshot() (string, bool) {
	d.t.Helper()
	var output strings.Builder
	var colored bool
	d.ui.screen.QueueUpdate(func() {
		cells, width, _ := d.screen.GetContents()
		for i := 0; i < len(cells); {
			if i > 0 && i%width == 0 {
				output.WriteByte('\n')
			}
			text := string(cells[i].Runes)
			output.WriteString(text)
			fg, bg, _ := cells[i].Style.Decompose()
			colored = colored || fg != tcell.ColorDefault || bg != tcell.ColorDefault
			// 宽字符的第二格可能残留旧模拟数据，但用户看不到。
			i += max(1, render.Width(text))
		}
	})
	return output.String(), colored
}

func (d uiDriver) expect(parts ...string) {
	d.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		output, _ := d.snapshot()
		all := true
		for _, part := range parts {
			all = all && strings.Contains(output, part)
		}
		if all {
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("waiting for %q; screen:\n%s", parts, output)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (d uiDriver) forbid(parts ...string) {
	d.t.Helper()
	output, _ := d.snapshot()
	for _, part := range parts {
		if strings.Contains(output, part) {
			d.t.Fatalf("unexpected %q; screen:\n%s", part, output)
		}
	}
}

func TestFullscreenTUIAndCLIShareManagementOperations(t *testing.T) {
	env := isolate(t)
	bootstrap := filepath.Join(env.home, "bootstrap.yaml")
	put(t, bootstrap, config("https://switch.example.invalid", "test-bootstrap"))
	invoke(t, "y\n", "import", "--no-edit", bootstrap)
	source := filepath.Join(env.home, "source with spaces.yaml")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			fmt.Fprint(w, `{"gitVersion":"v1.34.0"}`)
		} else {
			w.WriteHeader(201)
			fmt.Fprint(w, `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"test-user"}}}`)
		}
	}))
	defer server.Close()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	data := strings.Replace(config(server.URL, "test-tui"), "}\nusers:", ", certificate-authority-data: "+ca+"}\nusers:", 1)
	put(t, source, data+"- name: another\n  context: {cluster: cluster, user: operator}\n")

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("KubeNav", "Actions", "Selected context", "bootstrap")

	// 从侧栏打开导入，选择来源，再用方向键和空格选择上下文；全程不输入命令。
	d.press(tcell.KeyLeft, tcell.KeyDown, tcell.KeyEnter)
	d.expect("Import source", "Local kubeconfig file")
	d.press(tcell.KeyEnter)
	d.expect("Local kubeconfig path")
	d.typeText(source)
	d.press(tcell.KeyEnter)
	d.expect("Select contexts", "> [x] *", "another")
	d.press(tcell.KeyUp)
	d.typeText(" ")
	d.press(tcell.KeyDown)
	d.typeText(" ")
	d.press(tcell.KeyEnter)
	d.expect("Management info", "another")
	d.press(tcell.KeyCtrlU)
	d.typeText("Lab entry")
	d.press(tcell.KeyTab)
	d.typeText("team")
	d.press(tcell.KeyTab)
	d.typeText("west")
	d.press(tcell.KeyTab)
	d.typeText("from TUI")
	d.press(tcell.KeyTab, tcell.KeyEnter)
	d.expect("Import preview", "add: Lab entry", "> Cancel", "Write the previewed changes", "[y/N]")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Saved 1 entries", "Lab entry")
	d.ui.screen.QueueUpdate(func() {
		if item, ok := d.ui.selected(); !ok || item.Name != "Lab entry" {
			t.Error("导入成功后焦点未移到新增条目")
		}
	})
	d.expect("> a  Import")
	d.press(tcell.KeyRight)

	// 搜索、编辑元数据、探测、切换默认配置，再检查详情。
	d.typeText("/")
	d.expect("Search names, groups and tags")
	d.typeText("west")
	d.press(tcell.KeyEnter)
	d.expect("1/2 contexts", "Lab entry")
	d.typeText("e")
	d.expect("Management info", "from TUI")
	d.press(tcell.KeyCtrlU)
	d.typeText("Renamed")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Save this entry's management info", "> Cancel", "Renamed")
	d.typeText("y")
	d.expect("Management info saved: Renamed")
	d.typeText("p")
	d.expect("Probe", "Kubernetes version", "Service: available", "Identity check: identity verified", "Review API attempts", "v1.34.0", "v1:201")
	d.press(tcell.KeyEscape)
	d.typeText("u")
	d.expect("Global default: Renamed")
	d.press(tcell.KeyEnter)
	d.expect("Context details", "Cluster: cluster")
	d.press(tcell.KeyEscape)

	bundle := filepath.Join(env.home, "backup bundle.tar.gz")
	restored := filepath.Join(env.home, "alternate library")
	d.typeText("b")
	d.expect("Backup output path")
	d.typeText(bundle)
	d.press(tcell.KeyEnter)
	d.expect("Private backup saved (unencrypted credentials)")
	d.dismissIfDialog()
	previewRestore := func() {
		d.typeText("r")
		d.expect("Backup input path")
		d.typeText(bundle)
		d.press(tcell.KeyEnter)
		d.expect("Destination library")
		d.typeText(restored)
		d.press(tcell.KeyEnter)
		d.expect("Restore preview", "Entries: 2", "Cancel")
	}
	previewRestore()
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	if _, err := os.Stat(restored); !os.IsNotExist(err) {
		t.Fatalf("cancelling at the restore preview published the library: %v", err)
	}
	previewRestore()
	d.typeText("y")
	d.expect("Restored library")
	d.dismissIfDialog()

	d.typeText("d")
	d.expect("global default; switch it before deleting")
	d.press(tcell.KeyEscape)
	d.typeText("x")
	d.press(tcell.KeyUp)
	d.typeText("u")
	d.expect("Global default: bootstrap")
	d.press(tcell.KeyDown)
	d.typeText("d")
	d.expect("Delete entry", "Renamed", "Global default: not referenced", "Delete this entry", "> Cancel")
	d.press(tcell.KeyEnter) // 默认选中「取消」。
	d.expect("Cancelled.", "2/2 contexts", "Renamed")
	d.typeText("d")
	d.expect("Delete this entry", "Cancel")
	d.typeText("y")
	d.expect("Deleted entry and credential file: Renamed", "1/1 contexts")

	d.ui.screen.QueueUpdate(func() { d.screen.SetSize(55, 18) })
	d.post(tcell.NewEventResize(55, 18))
	d.expect("KubeNav", "Selected context", "bootstrap")
	quit()

	original := invoke(t, "", "ls")
	if strings.Contains(original, "Renamed") || !strings.Contains(original, "bootstrap") {
		t.Fatalf("CLI did not see TUI deletion:\n%s", original)
	}
	store, err := storage.New(restored)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries(t, store) {
		if entry.Name == "Renamed" && entry.Context == "another" && entry.Description == "from TUI" &&
			entry.Probe.Version == "v1.34.0" {
			return
		}
	}
	t.Fatal("restored catalog did not contain the TUI edit and probe")
}

func TestTUIImportAndSourceRefreshWaitForConfirmation(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	t.Chdir(env.home)
	source := filepath.Join(env.home, "source.yaml")
	put(t, source, config("https://before.example.invalid", "test-before"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Existing entry", source)
	original := entries(t, env.store)[0]
	candidate := filepath.Join(env.home, "candidate.yaml")
	put(t, candidate, config("https://other.example.invalid", "test-other"))

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("Existing entry")
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyEnter)
	d.expect("Local kubeconfig path")
	d.typeText(filepath.Base(candidate))
	d.press(tcell.KeyEnter)
	d.expect("Management info", "candidate")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Import preview", "add: candidate", "Cancel")
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	if got := entries(t, env.store); len(got) != 1 || got[0].ID != original.ID {
		t.Fatalf("import cancellation did not preserve the original catalog")
	}

	put(t, source, config("https://after.example.invalid", "test-after"))
	d.typeText("R")
	d.expect("Refresh preview", "refresh: Existing entry", "https://before.example.invalid", "https://after.example.invalid",
		"Direct references update; copies stay unchanged.", "> Cancel", "Refresh from source")
	d.forbid("test-before", "test-after")
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("Refresh preview", "refresh: Existing entry", "> Cancel", "Refresh from source")
	}
	if _, colored := d.snapshot(); colored {
		t.Fatal("NO_COLOR 下的刷新确认仍使用自定义颜色")
	}
	d.press(tcell.KeyEnd)
	d.expect("Existing shell and run copies stay unchanged.", "Refreshing clears the previous probe result.", "> Cancel")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	if got := entries(t, env.store)[0]; got.Digest != original.Digest {
		t.Fatal("refresh changed the configuration before confirmation")
	}
	d.typeText("R")
	d.expect("Refresh preview", "> Cancel")
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	if got := entries(t, env.store)[0]; got.Digest != original.Digest {
		t.Fatal("默认取消仍修改了受管配置")
	}
	d.typeText("R")
	d.expect("Refresh preview", "refresh: Existing entry", "Write the previewed changes")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Saved 1 entries")
	quit()
	if got := entries(t, env.store); len(got) != 1 || got[0].ID != original.ID ||
		got[0].Digest == original.Digest || got[0].Name != original.Name {
		t.Fatal("confirmed refresh did not replace only the selected entry's configuration")
	}
}

func TestTUIDirectoryResponsiveFocusAndEffectiveContext(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	const mixed = "研发 e\u0301 [red]"
	for _, entry := range []struct{ name, token, host string }{
		{"Alpha", "test-alpha", "alpha"}, {mixed, "test-mixed", "cjk"},
	} {
		path := filepath.Join(env.home, entry.host+".yaml")
		put(t, path, strings.Replace(config("https://"+entry.host+".example.invalid", entry.token), ", namespace: team", "", 1))
		invoke(t, "y\n", "import", "--no-edit", "--name", entry.name, "--group", "ops", path)
	}
	invoke(t, "", "use", "Alpha")
	ext := filepath.Join(env.home, "external config.yaml")
	put(t, ext, strings.ReplaceAll(config("https://outside.example.invalid", "test-outside"), "shared", "actual-context"))
	t.Setenv("KUBECONFIG", ext)

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("KubeNav  /  Context library", "Global default: Alpha", "Actions", "> * Alpha", "Status", "default (implicit)", "API Server", "* = global default")
	d.forbid("CURRENT", "┼", "test-mixed")
	d.press(tcell.KeyDown)
	d.expect(">   " + mixed)
	var selected string
	d.ui.screen.QueueUpdate(func() {
		item, _ := d.ui.selected()
		selected = item.ID
	})
	d.typeText("g")
	d.expect("Filter by exact group", "> ")
	d.typeText("ops")
	d.press(tcell.KeyEnter)
	d.expect("Group: ops", ">   "+mixed)
	d.press(tcell.KeyLeft)
	d.expect("> l  Catalog", "Group: ops")

	for _, size := range []struct{ w, h int }{{111, 18}, {112, 18}, {80, 18}, {71, 18}, {72, 18}, {60, 12}, {120, 24}} {
		d.resize(size.w, size.h)
		d.expect("Group: ops", ">   "+mixed, "not probed", "Enter Details")
		if size.w >= presentation.Wide {
			d.expect("Actions", "API Server")
		} else {
			d.forbid("Actions", "Tab Actions")
		}
		if output, colored := d.snapshot(); colored {
			t.Fatalf("NO_COLOR emitted custom colors at %d × %d:\n%s", size.w, size.h, output)
		}
		d.ui.screen.QueueUpdate(func() {
			item, ok := d.ui.selected()
			if !ok || item.ID != selected || !d.ui.table.HasFocus() || d.ui.group != "ops" {
				t.Errorf("resize changed selection/focus/filter: %q, %v, %q", item.ID, d.ui.table.HasFocus(), d.ui.group)
			}
		})
	}
	d.typeText("c")
	d.expect("Current context", "actual-context", "Outside the library", "Activation: KUBECONFIG", "external config.yaml")
	d.press(tcell.KeyEscape)
	d.expect(">   "+mixed, "Group: ops")
	d.resize(60, 12)
	d.press(tcell.KeyEnter)
	d.expect("Context details", selected, "Enter / Esc Close")
	d.press(tcell.KeyEnd)
	d.expect("Config file:", "Last probe:")
	output, _ := d.snapshot()
	_, pathRows, _ := strings.Cut(output, "Config file:")
	pathRows, _, _ = strings.Cut(pathRows, "Last probe:")
	joined := strings.Join(strings.Fields(strings.ReplaceAll(pathRows, "│", "")), "")
	if want := strings.Join(strings.Fields(env.store.Path(selected)), ""); joined != want {
		t.Fatalf("scrolling did not show the full config path: %q, want %q", joined, want)
	}
	d.press(tcell.KeyEscape)
	d.expect(">   " + mixed)
	d.typeText("/")
	d.expect("Search names, groups and tags")
	d.typeText("no such name")
	d.press(tcell.KeyEnter)
	d.expect("No contexts match", "0/2 contexts", "Search: no such name")
	d.forbid("The library is empty", "Enter Details")
	d.typeText("eud")
	d.forbid("Save", "Delete entry")
	d.typeText("x")
	d.expect("2/2 contexts", "> * Alpha")
	quit()
}

func TestTUIEmptyLibraryAndUndersizedConfirm(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "1")
	a := testApp(env, locale.SimplifiedChinese)
	d, quit := startTestUI(t, a)
	d.resize(60, 12)
	d.expect("配置库为空", "0/0 个环境")
	d.forbid("没有匹配", "Enter 详情")
	d.typeText("?")
	d.expect("键盘快捷键", "导航", "Enter / Esc 关闭")
	if snapshot, colored := d.snapshot(); colored {
		t.Fatalf("NO_COLOR emitted custom colors in help:\n%s", snapshot)
	}
	d.press(tcell.KeyPgDn)
	d.expect("条目", "从源刷新")
	d.press(tcell.KeyEscape)
	d.expect("配置库为空")
	quit()

	path := filepath.Join(env.home, "test.yaml")
	put(t, path, config("https://delete.example.invalid", "test-undersized"))
	invoke(t, "y\n", "import", "--no-edit", path)
	d, quit = startTestUI(t, a)
	d.resize(60, 12)
	d.typeText("d")
	d.expect("删除条目", "> 取消", "[y/N]", "凭据文件", "无法检查其他终端的引用")
	d.press(tcell.KeyDown)
	d.expect("> 删除")
	d.resize(35, 11)
	d.expect("请放大终端")
	d.forbid("删除条目", "[y/N]")
	d.typeText("y")
	d.press(tcell.KeyEnter)
	// 先让按键在“放大提示”状态下处理完，再恢复尺寸；避免 resize 更新先于按键执行造成时序差异。
	d.ui.screen.QueueUpdateDraw(func() {})
	if len(entries(t, env.store)) != 1 {
		t.Fatal("隐藏的确认提交了删除")
	}
	d.resize(60, 12)
	d.expect("> 删除", "[y/N]")
	d.press(tcell.KeyEscape)
	d.expect("已取消", "1/1 个环境")
	quit()
	if len(entries(t, env.store)) != 1 {
		t.Fatal("hidden confirmation deleted an entry")
	}
}

func TestTUIRejectsEmptySelectionAndSupportsCancellation(t *testing.T) {
	env := isolate(t)
	path := filepath.Join(env.home, "multiple.yaml")
	put(t, path, config("https://example.invalid/p9x", "synthetic")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	var out, diag bytes.Buffer
	code := Execute([]string{"import", "--refresh", "--no-edit", path}, strings.NewReader("1\nn\n"), &out, &diag)
	if code != 2 || !strings.Contains(diag.String(), "Select contexts") || !strings.Contains(diag.String(), "Import preview") ||
		strings.Contains(diag.String(), "/p9x") || out.Len() != 0 {
		t.Fatal("CLI 选择 context 后取消时未完整展示安全预览")
	}
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("KubeNav")
	for _, step := range []struct{ key, title string }{{"a", "Import source"}, {"b", "Backup output path"}, {"r", "Backup input path"}} {
		d.typeText(step.key)
		d.expect(step.title)
		d.press(tcell.KeyEscape)
		d.expect("Cancelled.")
	}
	d.typeText("P")
	d.expect("No entries to probe")
	open := func() {
		d.typeText("a")
		d.expect("Import source")
		d.press(tcell.KeyEnter)
		d.expect("Local kubeconfig path")
		d.typeText(path)
		d.press(tcell.KeyEnter)
		d.expect("Select contexts", "[x] * shared", "[ ]   secondary", "https://example.invalid")
		d.forbid("/p9x")
	}
	open()
	d.typeText(" ")
	d.press(tcell.KeyEnter)
	d.expect("Select at least one context")
	d.typeText("a")
	d.expect("[x]   secondary")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	open()
	d.press(tcell.KeyEnter)
	d.expect("Management info")
	d.press(tcell.KeyCtrlU, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("A name is required.")
	d.typeText("Selected")
	d.press(tcell.KeyTab, tcell.KeyBacktab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEnter)
	d.expect("Import preview", "add: Selected")
	d.forbid("/p9x")
	d.press(tcell.KeyPgDn, tcell.KeyHome)
	d.typeText("n")
	d.expect("Cancelled.")
	quit()
	if len(entries(t, env.store)) != 0 {
		t.Fatal("cancelled import wrote to library")
	}
}

func TestTUILegacyPartialImport(t *testing.T) {
	env := isolate(t)
	legacy := filepath.Join(env.home, ".kube", "config-")
	put(t, legacy+"valid", config("https://legacy.invalid", "synthetic"))
	put(t, legacy+"invalid", "bad: [")
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("KubeNav")
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Management info", "valid")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Import preview", "1 to write; 1 will not be written.")
	d.typeText("y")
	d.expect("Saved 1 entries; 1 not written.")
	d.press(tcell.KeyEscape)
	d.expect("1/1 contexts")
	d.typeText("e")
	d.expect("Management info")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	d.typeText("e")
	d.expect("Management info")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Edit preview", "None")
	d.typeText("n")
	d.expect("Cancelled.")
	if err := os.Remove(legacy + "valid"); err != nil {
		t.Fatal(err)
	}
	d.typeText("R")
	d.expect("No changes to write.")
	d.press(tcell.KeyEscape)
	quit()
	if got := entries(t, env.store); len(got) != 1 || got[0].Name != "valid" {
		t.Fatal("failed refresh changed library")
	}
}

func TestTUIStructuredPreviewKeepsFullValues(t *testing.T) {
	a := &terminalUI{backend: tuiBackend{lang: locale.English}, theme: tuiTheme{plain: true}}
	// 以不可分割的字素开头，确保换行后仍包含整个值和末尾。
	path := "/" + strings.Repeat("研发e\u0301", 20) + "/config.yaml"
	id := strings.Repeat("abc012", 15)
	source := importing.ImportSource{Kind: importing.SSHHost, Locator: "fixture.example"}
	importDoc := importDocument(locale.English, source, []importing.ImportItem{
		{Action: importing.ImportRefresh, Reason: importing.ImportKeepMetadata, ExistingID: id, Context: "testing",
			Metadata: model.Metadata{Name: "Mixed [red] name"}, Dependencies: []string{"external token file"},
			Refresh: importing.RefreshDiff{
				Source: model.Source{Kind: string(importing.SSHHost), Locator: "refresh-target.invalid", Path: path},
				Before: importing.RefreshConfig{Namespace: "default"},
				After:  importing.RefreshConfig{Namespace: "default", NamespaceImplicit: true}, ClearsHistory: true,
			}},
		{Action: importing.ImportSkip, Reason: importing.ImportSameBatch, Metadata: model.Metadata{Name: "Duplicate"}},
	}, []importing.ImportProblem{{Source: path, Context: "broken", Err: errors.New("invalid fixture")}})
	deleteDoc := removalDocument(locale.English, activation.RemovalPreview{Entry: model.Entry{ID: id, Name: "Target"}, Path: path, Copies: 1,
		References: []activation.Reference{{Path: "/known-reference"}, {Path: "/unknown-reference", Err: errors.New("check failed")}}}, true)
	restoreDoc := restoreDocument(locale.English, backup.RestorePreview{Target: path, Count: 7, Dependencies: map[string]int{"configured proxy": 2}})

	for _, tc := range []struct {
		doc  tuiDocument
		want []string
	}{
		{importDoc, []string{"refresh:", "Keeps the entry ID and management info.", "previous probe result", "external token file", "refresh-target.invalid",
			"Namespace before: default", "Namespace after: default (implicit)", "skip: Duplicate", "Invalid", "invalid fixture", "Mixed [red[] name"}},
		{deleteDoc, []string{"Global default: not referenced", "KUBECONFIG", "/known-reference", "/unknown-reference", "Other shells", "Active sessions will keep using"}},
		{restoreDoc, []string{"Entries: 7", "configured proxy: 2", "historical", "KUBECONFIG"}},
	} {
		for _, width := range []int{56, 76, 82} {
			value := a.documentText(tc.doc, width)
			for _, part := range tc.want {
				if !strings.Contains(value, part) && !strings.Contains(strings.Join(strings.Fields(value), " "), part) {
					t.Errorf("width %d: missing %q in %s", width, part, value)
				}
			}
			if !strings.Contains(strings.Join(strings.Fields(value), ""), path) {
				t.Errorf("width %d: full path lost in %s", width, value)
			}
			for _, line := range strings.Split(value, "\n") {
				if tview.TaggedStringWidth(line) > width {
					t.Errorf("width %d exceeded: %q", width, line)
				}
			}
		}
	}
}

type tuiRemoveAfterPrepare struct{ activation.Environment }

func (s tuiRemoveAfterPrepare) PrepareSwitch(target activation.SwitchTarget) (bool, error) {
	adopted, err := s.Environment.PrepareSwitch(target)
	if err != nil {
		return false, err
	}
	plan, err := s.PlanRemoval(target.ID, "")
	if err != nil {
		return false, err
	}
	return adopted, plan.Commit()
}

func TestReselectMissingTarget(t *testing.T) {
	for _, phase := range []string{"prepare", "commit", "session", "run"} {
		t.Run(phase, func(t *testing.T) {
			env, _, _ := importListFixtures(t)
			t.Setenv("TMPDIR", env.home)
			invoke(t, "", "use", "Alpha")
			a := testApp(env, locale.English)
			global := a.environment.DefaultID()
			missing, hint := "selected entry no longer exists", "select the target again"
			var copyPath string
			var before []byte
			switch phase {
			case "commit":
				a.environment = tuiRemoveAfterPrepare{a.environment}
			case "session", "run":
				lease, err := a.runtime.Open(phase, activation.SwitchTarget{ID: global}, "local")
				if err != nil {
					t.Fatal(err)
				}
				owner := a.runtime
				defer func() {
					if err := owner.Close(lease); err != nil {
						t.Error(err)
					}
				}()
				copyPath = lease.Path
				before, err = os.ReadFile(copyPath)
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv("KUBECONFIG", copyPath)
				t.Setenv("KUBENAV_SESSION", lease.ID)
				a = testApp(env, locale.SimplifiedChinese)
				missing, hint = "所选条目已不存在", "重新选择目标"
			}
			d, quit := startTestUI(t, a)
			d.resize(60, 16)
			d.press(tcell.KeyDown)
			d.expect(">   Beta")
			if phase != "commit" {
				invoke(t, "y\n", "rm", "Beta")
			}
			d.typeText("u")
			d.expect(missing, hint)
			d.press(tcell.KeyEscape)
			d.expect("> * Alpha")
			d.forbid("Beta")
			quit()
			if a.environment.DefaultID() != global {
				t.Fatal("global default changed")
			}
			if copyPath != "" {
				if after, err := os.ReadFile(copyPath); err != nil || !bytes.Equal(before, after) {
					t.Fatalf("copy changed or unreadable: %v", err)
				}
			}
		})
	}
}

type tuiBlockedSwitch struct {
	activation.Environment
	started chan struct{}
	release chan struct{}
}

func (s tuiBlockedSwitch) SwitchDefault(activation.SwitchTarget) (activation.SwitchResult, error) {
	close(s.started)
	<-s.release
	return activation.SwitchResult{}, errors.New("fixture write failure")
}

func TestTUIWritingDoesNotAdvertiseCancellation(t *testing.T) {
	env := isolate(t)
	path := filepath.Join(env.home, "fixture.yaml")
	put(t, path, config("https://fixture.example.invalid", "test-switch-failure"))
	invoke(t, "y\n", "import", "--no-edit", path)
	a := testApp(env, locale.English)
	started, release := make(chan struct{}), make(chan struct{})
	unblock := func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}
	defer unblock()
	a.environment = tuiBlockedSwitch{a.environment, started, release}
	d, quit := startTestUI(t, a)
	d.expect("fixture")
	d.typeText("u")
	d.expect("Writing changes")
	<-started
	d.forbid("Esc Cancel operation")
	d.press(tcell.KeyEscape, tcell.KeyCtrlC)
	d.expect("Writing changes")
	unblock()
	d.expect("Could not complete global switch", "fixture write failure", "Enter / Esc Close")
	d.forbid("select the target again")
	d.press(tcell.KeyEnter)
	d.expect(">   fixture", "Enter Details")
	quit()
}

func TestTUINonTTYOffersAlternativesWithoutControlSequences(t *testing.T) {
	env := isolate(t)
	for _, tc := range []struct{ language, reason string }{
		{"en", "tui requires an interactive terminal"}, {"zh-CN", "TUI 需要在交互式终端中运行"},
	} {
		put(t, env.settingsPath, fmt.Sprintf(`{"language":%q}`, tc.language))
		var out, diag bytes.Buffer
		if code := Execute([]string{"tui"}, strings.NewReader(""), &out, &diag); code != 1 || out.Len() != 0 {
			t.Fatalf("non-interactive tui: exit %d, stdout %q", code, out.String())
		}
		text := diag.String()
		if !strings.Contains(text, tc.reason) || !strings.Contains(text, "kubenav ls") ||
			!strings.Contains(text, "kubenav --help") || strings.ContainsRune(text, '\x1b') {
			t.Fatalf("unexpected diagnostic: %q", text)
		}
	}
}

type cancelBeforeSaveProbe struct{ probe.Observation }

func (cancelBeforeSaveProbe) ProbeEntry(ctx context.Context, _ string, _ time.Duration) (kube.Result, error) {
	<-ctx.Done()
	return kube.Result{Status: kube.Available, Version: "v1.32.7"}, ctx.Err()
}

func TestTUIProbeCancellationBeforeSave(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.observation = cancelBeforeSaveProbe{}
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.typeText("P")
	d.expect("Esc Cancel operation")
	d.press(tcell.KeyCtrlC)
	d.expect("v1.32.7", "could not save probe history", "Probe cancelled")
	d.press(tcell.KeyEscape)
	quit()
}

func TestTUIProbeCancellationReachesRequest(t *testing.T) {
	env := isolate(t)
	started, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		close(started)
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	source := filepath.Join(env.home, "probe.yaml")
	put(t, source, config(server.URL, "test-cancelled-probe"))
	invoke(t, "y\n", "import", "--no-edit", source)

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("not probed")
	d.typeText("P")
	d.expect("Esc Cancel operation")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("probe request did not start")
	}
	d.press(tcell.KeyCtrlC)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("probe request did not receive cancellation")
	}
	d.expect("Cancelled.", "not probed")
	quit()
	if got := entries(t, env.store)[0]; !got.Probe.Time.IsZero() {
		t.Fatal("cancelled probe was persisted")
	}
}

func TestTUISSHImportCancellationStopsRead(t *testing.T) {
	env := isolate(t)
	source := filepath.Join(env.home, "input.yaml")
	put(t, source, strings.Replace(config("https://other.example.invalid", "test-remote"),
		`token: "test-remote"`, `tokenFile: token.txt`, 1))
	bin := filepath.Join(env.home, "bin")
	ssh := filepath.Join(bin, "ssh")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, ssh); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(env.home, "ssh-started")
	t.Setenv("PATH", bin)
	t.Setenv("KN_TEST_SSH_SOURCE", source)
	t.Setenv("KN_TEST_SSH_STARTED", started)

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("The library is empty")
	d.typeText("a")
	d.expect("Import source", "SSH host")
	d.press(tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	d.expect("SSH alias")
	d.typeText("mock-ssh")
	d.press(tcell.KeyEnter)
	d.expect("Remote kubeconfig path")
	d.press(tcell.KeyEnter)
	d.expect("Esc Cancel operation")
	for deadline := time.Now().Add(3 * time.Second); ; {
		if _, err := os.Stat(started); err == nil {
			break
		} else if !os.IsNotExist(err) || time.Now().After(deadline) {
			t.Fatalf("SSH did not start reading the reference: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.", "The library is empty")
	quit()
	if got := entries(t, env.store); len(got) != 0 {
		t.Fatal("cancelled SSH import wrote to the library")
	}
}

func TestChineseTUILocalizesWorkflowAndPreservesData(t *testing.T) {
	env := isolate(t)
	put(t, env.settingsPath, defaultSettings)
	lang, err := loadLanguage(filepath.Dir(env.settingsPath))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(env.home, "Backup.yaml")
	put(t, source, config("https://demo.example.invalid", "test-chinese"))
	d, quit := startTestUI(t, testApp(env, lang))
	d.expect("Kubernetes 配置库", "环境列表", "配置库为空")
	d.typeText("a")
	d.expect("导入来源", "本地 kubeconfig 文件", "SSH 主机")
	d.press(tcell.KeyEnter)
	d.expect("本地 kubeconfig 路径")
	d.typeText(source)
	d.press(tcell.KeyEnter)
	d.expect("管理信息", "名称", "描述")
	d.press(tcell.KeyTab)
	d.typeText("研发")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("导入预览", "新增：Backup", "写入预览中的变更", "取消")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("已保存 1 个条目", "研发", "未探测")
	d.typeText("s")
	d.expect("按探测状态筛选", "全部状态", "未探测", "可用", "认证失败",
		"服务响应无效", "服务返回意外 HTTP 状态", "身份检查接口不可用")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("1/1 个环境", "探测：未探测", "Backup")
	d.press(tcell.KeyEnter)
	d.expect("环境详情", "集群引用：cluster", "本地文件")
	d.press(tcell.KeyEscape)
	quit()

	if got := invoke(t, "", "ls", "--status", "not probed"); !strings.Contains(got, "Backup") ||
		!strings.Contains(got, "研发") || !strings.Contains(got, "未知") || strings.Contains(got, "未探测") {
		t.Fatalf("localized UI altered stored data or CLI formatting:\n%s", got)
	}
}
