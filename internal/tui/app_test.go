package tui

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/storage"
)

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

	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("KubeNav", "Actions", "Selected context", "bootstrap")
	// 长临时路径用一次括号粘贴输入，避免 Race 下逐字符重绘耗尽后续断言时间。
	pastePath := func(path string) {
		d.post(tcell.NewEventPaste(true))
		d.typeText(path)
		d.post(tcell.NewEventPaste(false))
	}

	// 从侧栏打开导入，选择来源，再用方向键和空格选择上下文；全程不输入命令。
	d.press(tcell.KeyLeft, tcell.KeyDown, tcell.KeyEnter)
	d.expect("Import source", "Local kubeconfig file")
	d.press(tcell.KeyEnter)
	d.expect("Local kubeconfig path")
	pastePath(source)
	d.press(tcell.KeyEnter)
	d.expect("Select contexts", "> [x] *", "another", "F1 Details")
	d.press(tcell.KeyF1)
	d.expect("Context details", "source with spaces.yaml", server.URL)
	d.press(tcell.KeyEnter)
	d.expect("Select contexts", "> [x] *")
	d.press(tcell.KeyUp)
	d.typeText(" ")
	d.press(tcell.KeyDown)
	d.typeText(" ")
	d.press(tcell.KeyEnter)
	d.expect("Management info", "another")
	d.press(tcell.KeyCtrlU)
	d.typeText("Lab entry")
	d.press(tcell.KeyF1)
	d.expect("Context details", "Context: another")
	d.press(tcell.KeyEscape)
	d.expect("Management info", "Lab entry")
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
	d.expect("◆ KubeNav / Context details", "Cluster: cluster")
	d.press(tcell.KeyEscape)

	bundle := filepath.Join(env.home, "backup bundle.tar.gz")
	restored := filepath.Join(env.home, "alternate library")
	d.typeText("b")
	d.expect("Backup output path")
	pastePath(bundle)
	d.press(tcell.KeyEnter)
	d.expect("Private backup saved (unencrypted credentials)")
	d.dismissIfDialog()
	previewRestore := func() {
		d.typeText("r")
		d.expect("Backup input path")
		pastePath(bundle)
		d.press(tcell.KeyEnter)
		d.expect("Destination library")
		pastePath(restored)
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

func TestTUIEmptyLibraryAndUndersizedConfirm(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "1")
	a := testApp(env, i18n.SimplifiedChinese)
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
	d.forbid("条目数")
	d.press(tcell.KeyEnd)
	d.expect("关闭与退出", "关闭、取消或退出")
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
	code := executeCLI([]string{"import", "--refresh", "--no-edit", path}, strings.NewReader("1\nn\n"), &out, &diag)
	if code != 2 || !strings.Contains(diag.String(), "Select contexts") || !strings.Contains(diag.String(), "Import preview") ||
		strings.Contains(diag.String(), "/p9x") || out.Len() != 0 {
		t.Fatal("CLI 选择 context 后取消时未完整展示安全预览")
	}
	d, quit := startTestUI(t, testApp(env, i18n.English))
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
	d.typeText("a")
	d.expect("[x]   secondary")
	d.press(tcell.KeyEnter)
	d.expect("Management info 1/2", "Esc Cancel batch")
	d.press(tcell.KeyCtrlU, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("A name is required.")
	d.typeText("Selected")
	d.expect("Tab / Enter Next", "Esc Cancel batch")
	d.forbid("A name is required.")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab)
	d.expect("Tab Next · Enter Select", "Esc Cancel batch")
	d.press(tcell.KeyEnter)
	d.expect("Management info 2/2")
	d.press(tcell.KeyEscape)
	d.expect("Batch cancelled. Nothing saved.")
	if len(entries(t, env.store)) != 0 {
		t.Fatal("取消第二项仍写入了第一项")
	}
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

func TestChineseTUILocalizesWorkflowAndPreservesData(t *testing.T) {
	env := isolate(t)
	put(t, env.settingsPath, `{"language":"zh-CN"}`)
	lang := i18n.SimplifiedChinese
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
