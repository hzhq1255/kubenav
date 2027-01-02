package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestCatalogHeightKeepsFirstSelection(t *testing.T) {
	d, quit := startTestUI(t, testApp(isolate(t), i18n.English))
	defer quit()
	d.resize(100, 32)
	d.ui.screen.QueueUpdateDraw(func() {
		for i := 0; i < 8; i++ {
			name := fmt.Sprintf("cluster-%03d", i)
			d.ui.rows = append(d.ui.rows, environment.Item{Entry: model.Entry{ID: name, Name: name}})
		}
		d.ui.globalID = "cluster-000"
		d.ui.renderRows([]string{d.ui.globalID})
	})
	d.expect("> * cluster-000", "cluster-007")
	d.resize(100, 12)
	d.expect("> * cluster-000")
}

func TestCatalogHeightKeepsLastSelection(t *testing.T) {
	d, quit := startTestUI(t, testApp(isolate(t), i18n.English))
	defer quit()
	d.resize(100, 32)
	d.ui.screen.QueueUpdateDraw(func() {
		for i := 0; i < 80; i++ {
			name := fmt.Sprintf("cluster-%03d", i)
			d.ui.rows = append(d.ui.rows, environment.Item{Entry: model.Entry{ID: name, Name: name}})
		}
		d.ui.globalID = "cluster-079"
		d.ui.renderRows([]string{d.ui.globalID})
	})
	for _, height := range []int{32, 18, 17, 16, 15, 12, 30} {
		d.resize(100, height)
		d.expect("> * cluster-079")
		if height >= 18 {
			d.expect("Search names, groups and tags", "Global default: cluster-079")
		}
	}
}

func TestWideCatalogExpandsName(t *testing.T) {
	d, quit := startTestUI(t, testApp(isolate(t), i18n.English))
	defer quit()
	name := "production-华东-支付-system-long-cluster-name-001"
	d.resize(209, 48)
	d.ui.screen.QueueUpdateDraw(func() {
		d.ui.rows = []environment.Item{{Entry: model.Entry{ID: "test", Name: name}}}
		d.ui.renderRows(nil)
	})
	d.expect("1 context")
	frame, _ := d.snapshot()
	if strings.Count(frame, name) < 2 {
		t.Error("目录与摘要应同时显示全名")
	}
}

func TestTallDirectoryCountsStatusLines(t *testing.T) {
	d, quit := startTestUI(t, testApp(isolate(t), i18n.English))
	defer quit()
	d.resize(36, 56)
	d.ui.screen.QueueUpdateDraw(func() {
		for i := range 10 {
			name := fmt.Sprintf("entry-%02d", i)
			d.ui.rows = append(d.ui.rows, environment.Item{Entry: model.Entry{ID: name, Name: name}, ConfigProblem: fmt.Errorf("invalid")})
		}
		d.ui.renderRows(nil)
	})
	d.expect("10 contexts")
	frame, _ := d.snapshot()
	if !strings.Contains(frame, "entry-09") || strings.Count(frame, "Status: invalid config") != 10 {
		t.Fatalf("窄屏状态续行未计入目录高度：\n%s", frame)
	}
}

func TestTUIDirectoryKeepsNameAndCheckSpaceDistinct(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	data := []byte(strings.Replace(config("https://api-shanghai-01.example.invalid:6443", "synthetic"),
		"namespace: team", "namespace: production", 1))
	names := []string{
		"华东生产集群-01", "华东生产集群-02",
		"很长的名称集群共享前缀测试节点-01", "很长的名称集群共享前缀测试节点-02",
		"重复条目", "重复条目",
	}
	var changes []storage.Change
	for i, name := range names {
		changes = append(changes, storage.Change{Entry: model.Entry{
			ID: fmt.Sprintf("%032x", i+1), Digest: storage.Digest(data), Context: "shared",
			Name: name, Group: "platform", Tags: []string{"core", "prod"},
		}, Data: data})
	}
	if err := env.store.InTransaction(func(tx storage.Transaction) error { return tx.Apply(changes) }); err != nil {
		t.Fatal(err)
	}
	d, quit := startTestUI(t, testApp(env, i18n.SimplifiedChinese))
	quitEarly := true
	defer func() {
		if quitEarly {
			quit()
		}
	}()
	d.resize(120, 28)
	d.expect("华东生产集群-01", "华东生产集群-02")
	d.forbid("华东生产集群-…")

	rowLines := func(output, needle string) []string {
		var rows []string
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, needle) && strings.Contains(line, "未探测") {
				rows = append(rows, line)
			}
		}
		return rows
	}
	output, _ := d.snapshot()
	longRows := rowLines(output, "很长的名称")
	if len(longRows) != 2 || longRows[0] == longRows[1] ||
		!strings.Contains(longRows[0], "节点-01") || !strings.Contains(longRows[1], "节点-02") {
		t.Fatalf("同前缀名称应保留节点后缀：\n%s", output)
	}
	duplicateRows := rowLines(output, "重复条目")
	if len(duplicateRows) != 2 || duplicateRows[0] == duplicateRows[1] ||
		!strings.Contains(duplicateRows[0], "重复条目 [") || !strings.Contains(duplicateRows[1], "重复条目 [") {
		t.Fatalf("原名重复应以稳定编号区分：\n%s", output)
	}

	d.typeText("/")
	d.typeText("共享前缀")
	d.press(tcell.KeyEnter)
	d.expect("2/6 个环境", "共享前缀", "很长的名称")
	d.forbid("[ ]")
	var selected string
	d.ui.screen.QueueUpdate(func() { item, _ := d.ui.selected(); selected = item.ID })
	d.typeText(" ")
	d.expect("[x]", "已勾选 1 项")
	checkState := func(wantChecked bool) {
		d.t.Helper()
		d.ui.screen.QueueUpdate(func() {
			item, ok := d.ui.selected()
			_, checked := d.ui.checked[selected]
			if !ok || item.ID != selected || checked != wantChecked || d.ui.query != "共享前缀" {
				t.Errorf("布局变化改变了焦点、筛选或勾选：id=%q/%q checked=%t query=%q",
					item.ID, selected, checked, d.ui.query)
			}
		})
	}
	for _, size := range []struct{ w, h int }{{80, 28}, {60, 24}, {120, 36}, {120, 28}} {
		d.resize(size.w, size.h)
		d.expect("很长的名称")
		checkState(true)
		output, _ := d.snapshot()
		rows := rowLines(output, "很长的名称")
		if len(rows) != 2 || rows[0] == rows[1] ||
			!strings.Contains(rows[0], "-01") || !strings.Contains(rows[1], "-02") {
			t.Fatalf("缩放 %d×%d 后截断名称仍应可区分：\n%s", size.w, size.h, output)
		}
	}
	d.typeText("x")
	d.expect("6 个环境", "已勾选 1 项")
	d.ui.screen.QueueUpdate(func() {
		item, ok := d.ui.selected()
		_, checked := d.ui.checked[selected]
		if !ok || item.ID != selected || !checked || d.ui.query != "" {
			t.Errorf("清除筛选后丢失焦点或勾选：id=%q/%q checked=%t query=%q", item.ID, selected, checked, d.ui.query)
		}
	})
	quit()
	quitEarly = false
}

func TestCatalogDisplayNamesSwitchNumberingOnCollision(t *testing.T) {
	var rows []environment.Item
	for i, suffix := range []string{"A", "A", "B", "B"} {
		rows = append(rows, environment.Item{Entry: model.Entry{
			ID: fmt.Sprint(i + 1), Name: "abcdefghijklmnop-" + suffix,
		}})
	}
	wide, _ := catalogDisplayNames(rows, 30)
	narrow, _ := catalogDisplayNames(rows, 14)
	restored, _ := catalogDisplayNames(rows, 30)
	for i, row := range rows {
		id := row.ID
		if wide[id] != fmt.Sprintf("%s [%d]", row.Name, i%2+1) ||
			!strings.HasSuffix(narrow[id], " #"+id) || restored[id] != wide[id] {
			t.Fatalf("ID %s 缩放前后标记不符：%q → %q → %q", id, wide[id], narrow[id], restored[id])
		}
	}
}

func TestCatalogDisplayNamesStableAndUnique(t *testing.T) {
	prefix := "01234567890123456789012345" // 26 格，刚好是宽度 30 加 [1] 后缀后剩余的可见前缀。
	rows := []environment.Item{
		{Entry: model.Entry{ID: "same-1", Name: "重复条目"}},
		{Entry: model.Entry{ID: "same-2", Name: "重复条目"}},
		{Entry: model.Entry{ID: "long-1", Name: "shared-prefix-very-long-cluster-name-0001"}},
		{Entry: model.Entry{ID: "long-2", Name: "shared-prefix-very-long-cluster-name-0002"}},
		{Entry: model.Entry{ID: "cross-a1", Name: prefix + "A" + strings.Repeat("x", 12)}},
		{Entry: model.Entry{ID: "cross-a2", Name: prefix + "A" + strings.Repeat("x", 12)}},
		{Entry: model.Entry{ID: "cross-b1", Name: prefix + "B" + strings.Repeat("x", 12)}},
		{Entry: model.Entry{ID: "cross-b2", Name: prefix + "B" + strings.Repeat("x", 12)}},
	}
	tags := make(map[string]string)
	for _, width := range []int{30, 24, 20, 12} {
		names, _ := catalogDisplayNames(rows, width)
		seen := make(map[string]string, len(rows))
		for _, item := range rows {
			name := names[item.ID]
			if name == "" {
				t.Fatalf("width=%d: %s 名称为空", width, item.ID)
			}
			if other, ok := seen[name]; ok {
				t.Fatalf("width=%d: %s 与 %s 显示同名 %q", width, item.ID, other, name)
			}
			seen[name] = item.ID
		}
		if names["same-1"] != "重复条目 [1]" || names["same-2"] != "重复条目 [2]" {
			t.Fatalf("width=%d: 原同名编号被改动：%q, %q", width, names["same-1"], names["same-2"])
		}
		if !strings.HasSuffix(names["long-1"], "001") || !strings.HasSuffix(names["long-2"], "002") {
			t.Errorf("关键后缀丢失: %v", names)
		}
		for _, id := range []string{"cross-a1", "cross-a2", "cross-b1", "cross-b2"} {
			name := names[id]
			cut := strings.LastIndex(name, " #")
			if cut < 0 {
				t.Fatalf("width=%d: %s 缺少截断冲突编号：%q", width, id, name)
			}
			tag := name[cut:]
			if previous, ok := tags[id]; ok && previous != tag {
				t.Fatalf("width=%d: %s 编号从 %q 变为 %q", width, id, previous, tag)
			}
			tags[id] = tag
		}
	}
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

	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("KubeNav  /  Context library", "Global default: Alpha", "Actions", "> * Alpha", "Status", "default", "API Server")
	d.forbid("* = global default", "Probe results are historical.")
	d.typeText("?")
	d.press(tcell.KeyEnd)
	d.expect("* = global default", "Probe results are historical.")
	d.press(tcell.KeyEscape)
	d.expect("> * Alpha")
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
	pathRows, _, _ = strings.Cut(pathRows, "04  Probe history")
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
	d.expect("No contexts match", "0/2 contexts", "no such name")
	d.forbid("The library is empty", "Enter Details")
	d.typeText("eud")
	d.forbid("Save", "Delete entry")
	d.typeText("x")
	d.expect("2 contexts", "> * Alpha")
	quit()
}
