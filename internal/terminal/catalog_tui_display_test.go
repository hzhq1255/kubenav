package terminal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
)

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
	var changes []library.Change
	for i, name := range names {
		changes = append(changes, library.Change{Entry: catalog.Entry{
			ID: fmt.Sprintf("%032x", i+1), Digest: library.Digest(data), Context: "shared",
			Name: name, Group: "platform", Tags: []string{"core", "prod"},
		}, Data: data})
	}
	if err := env.store.With(func(tx *library.Session) error { return tx.Apply(changes) }); err != nil {
		t.Fatal(err)
	}
	d, quit := startTestUI(t, testApp(env, locale.SimplifiedChinese))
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
			if strings.Contains(line, needle) && (strings.Contains(line, "[ ]") || strings.Contains(line, "[x]")) {
				rows = append(rows, line)
			}
		}
		return rows
	}
	output, _ := d.snapshot()
	longRows := rowLines(output, "很长的名称集群共享前缀")
	if len(longRows) != 2 || longRows[0] == longRows[1] ||
		!strings.Contains(longRows[0], "… #") || !strings.Contains(longRows[1], "… #") {
		t.Fatalf("长同前缀名称应截断并以稳定编号区分：\n%s", output)
	}
	duplicateRows := rowLines(output, "重复条目")
	if len(duplicateRows) != 2 || duplicateRows[0] == duplicateRows[1] ||
		!strings.Contains(duplicateRows[0], "重复条目 [") || !strings.Contains(duplicateRows[1], "重复条目 [") {
		t.Fatalf("原名重复应以稳定编号区分：\n%s", output)
	}

	d.typeText("/")
	d.typeText("共享前缀")
	d.press(tcell.KeyEnter)
	d.expect("2/6 个环境", "搜索：共享前缀", "很长的名称集群共享前缀", "[ ]")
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
		d.expect("很长的名称集群共享前缀")
		checkState(true)
		output, _ := d.snapshot()
		rows := rowLines(output, "很长的名称集群共享前缀")
		if len(rows) != 2 || rows[0] == rows[1] ||
			!strings.Contains(rows[0], "… #") || !strings.Contains(rows[1], "… #") {
			t.Fatalf("缩放 %d×%d 后截断名称仍应可区分：\n%s", size.w, size.h, output)
		}
	}
	d.typeText("x")
	d.expect("6/6 个环境", "已勾选 1 项")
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
	var rows []directory.Item
	for i, suffix := range []string{"A", "A", "B", "B"} {
		rows = append(rows, directory.Item{Entry: catalog.Entry{
			ID: fmt.Sprint(i + 1), Name: "abcdefghijklmnop-" + suffix,
		}})
	}
	wide := catalogDisplayNames(rows, 30)
	narrow := catalogDisplayNames(rows, 14)
	restored := catalogDisplayNames(rows, 30)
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
	rows := []directory.Item{
		{Entry: catalog.Entry{ID: "same-1", Name: "重复条目"}},
		{Entry: catalog.Entry{ID: "same-2", Name: "重复条目"}},
		{Entry: catalog.Entry{ID: "long-1", Name: "shared-prefix-very-long-cluster-name-0001"}},
		{Entry: catalog.Entry{ID: "long-2", Name: "shared-prefix-very-long-cluster-name-0002"}},
		{Entry: catalog.Entry{ID: "cross-a1", Name: prefix + "A" + strings.Repeat("x", 12)}},
		{Entry: catalog.Entry{ID: "cross-a2", Name: prefix + "A" + strings.Repeat("x", 12)}},
		{Entry: catalog.Entry{ID: "cross-b1", Name: prefix + "B" + strings.Repeat("x", 12)}},
		{Entry: catalog.Entry{ID: "cross-b2", Name: prefix + "B" + strings.Repeat("x", 12)}},
	}
	tags := make(map[string]string)
	for _, width := range []int{30, 24, 20, 12} {
		names := catalogDisplayNames(rows, width)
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
		for _, id := range []string{"long-1", "long-2", "cross-a1", "cross-a2", "cross-b1", "cross-b2"} {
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
