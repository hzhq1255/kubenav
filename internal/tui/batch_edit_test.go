package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const batchFixtureName = "研发 e\u0301"

func batchEditFixture(t *testing.T) (sandbox, model.Entry, model.Entry, map[string][]byte) {
	t.Helper()
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	for _, fixture := range []struct{ context, name, group, tags string }{
		{"front", batchFixtureName, "frontend", "保留,legacy"},
		{"back", batchFixtureName, "backend", "其他"},
		{"other", "项目", "", ""},
	} {
		path := filepath.Join(env.home, fixture.context+".yaml")
		put(t, path, strings.ReplaceAll(config("https://"+fixture.context+".example.invalid", "synthetic"), "shared", fixture.context))
		invoke(t, "y\n", "import", "--no-edit", "--name", fixture.name, "--group", fixture.group, "--tags", fixture.tags,
			"--description", "fixture "+fixture.context, path)
	}
	var front, back model.Entry
	files := make(map[string][]byte)
	for _, entry := range entries(t, env.store) {
		data, err := os.ReadFile(env.store.Path(entry.ID))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.ID] = data
		switch entry.Context {
		case "front":
			front = entry
		case "back":
			back = entry
		}
	}
	front.Probe = model.Probe{Time: time.Unix(20, 0).UTC(), Status: "available", Version: "v1.36.0", Outcome: model.ProbePassed}
	if err := env.store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: front}})
	}); err != nil {
		t.Fatal(err)
	}
	invoke(t, "", "use", front.ID)
	return env, front, back, files
}

func batchCheckSameName(d uiDriver) {
	d.t.Helper()
	d.expect(batchFixtureName+" [1]", batchFixtureName+" [2]")
	d.forbid("[ ]")
	d.typeText(" ")
	d.press(tcell.KeyDown)
	d.typeText(" ")
}

func batchFilterGroup(d uiDriver, label string) {
	d.t.Helper()
	d.typeText("g")
	d.expect(label)
	d.typeText("frontend")
	d.press(tcell.KeyEnter)
}

func TestTUIBatchEditSameNameHiddenAndResponsive(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
	}{{"en", i18n.English}, {"zh-CN", i18n.SimplifiedChinese}} {
		t.Run(tc.name, func(t *testing.T) {
			copyFor := func(en, zh string) string {
				if tc.lang == i18n.SimplifiedChinese {
					return zh
				}
				return en
			}
			env, front, back, files := batchEditFixture(t)
			before := entries(t, env.store)
			d, quit := startTestUI(t, testApp(env, tc.lang))
			d.expect(copyFor("Space Check", "空格勾选"))
			batchCheckSameName(d)
			d.expect(copyFor("2 checked", "已勾选 2 项"), "* "+batchFixtureName, "[x]")
			d.typeText(" ") // 只取消光标所在的同名条目。
			d.expect(copyFor("1 checked", "已勾选 1 项"))
			d.typeText(" ")
			batchFilterGroup(d, copyFor("Filter by exact group", "按分组筛选"))

			for _, width := range []int{60, 80, 120} {
				d.resize(width, 28)
				d.expect(copyFor("2 checked", "已勾选 2 项"), copyFor("1 hidden by filters", "1 项被筛选隐藏"),
					"> * "+batchFixtureName, "[x]", copyFor("E Batch edit", "E 批量编辑"), copyFor("X Clear checks", "X 清除勾选"))
				if output, colored := d.snapshot(); colored {
					t.Fatalf("NO_COLOR 宽度 %d:\n%s", width, output)
				}
			}
			d.resize(60, 12)
			d.expect(copyFor("1 hidden by filters", "1 项被筛选隐藏"), "> * "+batchFixtureName, "[x]",
				copyFor("E Batch edit", "E 批量编辑"), copyFor("X Clear checks", "X 清除勾选"))
			d.resize(60, 28)
			d.typeText("?")
			d.expect(copyFor("Keyboard shortcuts", "键盘快捷键"), "g / s / x")
			d.press(tcell.KeyPgDn)
			d.expect(copyFor("Batch selection", "批量勾选"), "Space", copyFor("without clearing filters", "保留筛选条件"))
			d.press(tcell.KeyEscape)
			d.typeText("x")
			d.expect(copyFor("3 contexts", "3 个环境"), copyFor("2 checked", "已勾选 2 项"), batchFixtureName+" [2]")

			// 零匹配时也不能把勾选当作零目标。
			d.typeText("/")
			d.expect(copyFor("Search names, groups and tags", "搜索名称、分组和标签"))
			d.typeText("does-not-match")
			d.press(tcell.KeyEnter)
			d.expect(copyFor("0/3 contexts", "0/3 个环境"), copyFor("2 hidden by filters", "2 项被筛选隐藏"))

			openBatch := func() {
				d.typeText("E")
				d.expect(copyFor("Batch edit · Group", "批量编辑 · 分组"), copyFor("> Keep group", "> 保留原分组"),
					copyFor("Set group", "设置分组"), copyFor("Clear group", "清空分组"))
			}
			inputTags := func(add, remove string) {
				d.expect(copyFor("Add tags", "添加标签"))
				d.typeText(add)
				d.press(tcell.KeyEnter)
				d.expect(copyFor("Remove tags", "移除标签"))
				d.typeText(remove)
				d.press(tcell.KeyEnter)
			}
			openBatch()
			d.press(tcell.KeyEnter)
			inputTags("", "")
			d.expect(copyFor("No changes to management info.", "管理信息无变更。"))
			d.forbid(copyFor("Save batch changes", "保存批量变更"))
			d.press(tcell.KeyEscape)

			openBatch()
			d.press(tcell.KeyEnter)
			inputTags("新标签", "legacy")
			for _, width := range []int{60, 80, 120} {
				d.resize(width, 28)
				d.expect(copyFor("Batch edit preview", "批量编辑预览"), copyFor("> Cancel", "> 取消"),
					copyFor("Includes 2 checked entries", "包含 2 个被筛选隐藏的已勾选条目"), front.ID, back.ID, "新标签")
			}
			d.press(tcell.KeyEnter)
			d.expect(copyFor("Cancelled.", "已取消。"), copyFor("2 checked", "已勾选 2 项"))
			if !reflect.DeepEqual(entries(t, env.store), before) {
				t.Fatal("预览或默认取消写入了管理信息")
			}

			openBatch()
			d.press(tcell.KeyDown, tcell.KeyEnter)
			d.expect(copyFor("New group", "新分组"))
			d.press(tcell.KeyEnter)
			d.expect(copyFor("A group name is required", "请输入分组名称"))
			d.typeText("统一研发")
			d.press(tcell.KeyEnter)
			inputTags("新标签", "legacy")
			d.expect(copyFor("Save changes to 2 of 2 checked entries", "保存 2 项变更？共勾选 2 项"), copyFor("> Cancel", "> 取消"), "统一研发")
			d.press(tcell.KeyEnd)
			d.expect("统一研发", "新标签", copyFor("Save batch changes", "保存批量变更"))
			d.press(tcell.KeyDown, tcell.KeyEnter)
			d.expect(copyFor("Entries updated: 2", "已批量保存 2 个条目的变更。"))
			d.forbid(copyFor("2 checked", "已勾选 2 项"))
			d.typeText("x")

			// 独立验证清空分组，不把它当作留空或影响未勾选的同名条目。
			d.expect(copyFor("3 contexts", "3 个环境"))
			var clearedID string
			d.ui.screen.QueueUpdate(func() {
				item, _ := d.ui.selected()
				clearedID = item.ID
			})
			if clearedID != front.ID && clearedID != back.ID {
				t.Fatal("清空分组前没有选中同名测试条目")
			}
			d.typeText(" ")
			openBatch()
			d.press(tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
			inputTags("", "")
			d.expect(clearedID, copyFor("Group (after): —", "分组（新值）：—"))
			d.typeText("y")
			d.expect(copyFor("Entries updated: 1", "已批量保存 1 个条目的变更。"))
			quit()

			for i, entry := range entries(t, env.store) {
				want := before[i]
				switch entry.ID {
				case front.ID:
					want.Group, want.Tags = "统一研发", []string{"保留", "新标签"}
				case back.ID:
					want.Group, want.Tags = "统一研发", []string{"其他", "新标签"}
				}
				if entry.ID == clearedID {
					want.Group = ""
				}
				if !reflect.DeepEqual(entry, want) {
					t.Fatalf("%s: 批量编辑未按所勾选的 ID 保留或变更目标字段", entry.ID)
				}
				if data, err := os.ReadFile(env.store.Path(entry.ID)); err != nil || !bytes.Equal(data, files[entry.ID]) {
					t.Fatalf("%s: 配置字节发生变化: %v", entry.ID, err)
				}
			}
		})
	}
}

func TestTUIBatchEditFocusAtMinimumSize(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	const query = "wide-search-only-on-global-default-0123456789"
	const group = "long-group-for-minimum-terminal-0123456789"
	data := []byte(config("https://batch.example.invalid", "synthetic"))
	var changes []storage.Change
	for i := 0; i < 11; i++ {
		entry := model.Entry{ID: fmt.Sprintf("%032x", i+1), Digest: storage.Digest(data), Context: "shared",
			Name: fmt.Sprintf("Other %02d", i)}
		if i == 0 {
			entry.Name, entry.Group, entry.Tags = "Focus", group, []string{query}
			entry.Probe = model.Probe{Time: time.Unix(20, 0).UTC(), Status: "available", Outcome: model.ProbePassed}
		}
		changes = append(changes, storage.Change{Entry: entry, Data: data})
	}
	if err := env.store.InTransaction(func(tx storage.Transaction) error { return tx.Apply(changes) }); err != nil {
		t.Fatal(err)
	}
	invoke(t, "", "use", changes[0].Entry.ID)
	for _, tc := range []struct {
		name string
		lang i18n.Language
	}{{"en", i18n.English}, {"zh-CN", i18n.SimplifiedChinese}} {
		t.Run(tc.name, func(t *testing.T) {
			text := func(en, zh string) string {
				if tc.lang == i18n.SimplifiedChinese {
					return zh
				}
				return en
			}
			d, quit := startTestUI(t, testApp(env, tc.lang))
			d.expect("> * Focus", text("11 contexts", "11 个环境"))
			for i := 0; i < 11; i++ {
				d.typeText(" ")
				if i < 10 {
					d.press(tcell.KeyDown)
				}
			}
			checked := text("11 checked", "已勾选 11 项")
			hidden := text("10 hidden by filters", "10 项被筛选隐藏")
			d.expect(checked)
			set := func(key, prompt, value string) {
				d.typeText(key)
				d.expect(prompt)
				d.post(tcell.NewEventPaste(true))
				d.typeText(value)
				d.post(tcell.NewEventPaste(false))
				d.press(tcell.KeyEnter)
			}
			set("/", text("Search names, groups and tags", "搜索名称、分组和标签"), query)
			set("g", text("Filter by exact group", "按分组筛选"), group)
			d.typeText("s")
			d.expect(text("Filter by exact probe status", "按探测状态筛选"))
			d.press(tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
			probe := text("Probe: available", "探测：可用")
			d.expect(probe, text("1/11 contexts", "1/11 个环境"), checked, hidden)

			// 固定表头不是焦点行；两种语言均须看到可按空格的实际条目。
			d.resize(36, 12)
			d.expect("> * Focus", "[x]", checked, hidden, probe, text("Search: wide-search", "搜索：wide-search"),
				text("Group: long-group", "分组：long-group"))
			d.typeText(" ")
			d.expect("> * Focus", text("10 checked", "已勾选 10 项"), hidden)
			d.forbid("[ ]", "[x]")
			d.typeText(" ")
			d.expect("> * Focus", "[x]", checked, hidden)
			d.resize(60, 18)
			d.expect("> * Focus", checked, hidden, text("Global default: Focus", "全局默认：Focus"))
			d.forbid(text("Probe results are historical.", "探测结果为历史记录。"))
			quit()
		})
	}
}

func TestTUIBatchEditTagConflictKeepsDraft(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
	}{{"en", i18n.English}, {"zh-CN", i18n.SimplifiedChinese}} {
		t.Run(tc.name, func(t *testing.T) {
			text := func(en, zh string) string {
				if tc.lang == i18n.SimplifiedChinese {
					return zh
				}
				return en
			}
			env, front, back, _ := batchEditFixture(t)
			before := entries(t, env.store)
			d, quit := startTestUI(t, testApp(env, tc.lang))
			d.resize(60, 24)
			batchCheckSameName(d)
			checked := text("2 checked", "已勾选 2 项")
			d.expect(checked)
			conflict := func() {
				d.typeText("E")
				d.expect(text("Batch edit · Group", "批量编辑 · 分组"))
				d.press(tcell.KeyDown, tcell.KeyEnter)
				d.expect(text("New group", "新分组"))
				d.typeText("重试组")
				d.press(tcell.KeyEnter)
				d.expect(text("Add tags", "添加标签"))
				d.typeText("重叠, 新增")
				d.press(tcell.KeyEnter)
				remove := text("Remove tags", "移除标签")
				d.expect(remove)
				d.typeText("其他, 重叠")
				d.press(tcell.KeyEnter)
				d.expect(remove, "> 其他, 重叠", text("cannot add and remove the same tag", "不能同时添加和移除同一标签。"))
				d.forbid(text("Batch edit preview", "批量编辑预览"))
			}
			conflict()
			d.press(tcell.KeyEscape)
			d.expect(text("Cancelled.", "已取消。"), checked)
			if !reflect.DeepEqual(entries(t, env.store), before) {
				t.Fatal("取消冲突修正后写入了草稿")
			}

			conflict()
			d.press(tcell.KeyEnd, tcell.KeyBackspace2, tcell.KeyBackspace2)
			d.press(tcell.KeyEnter)
			d.expect(text("Batch edit preview", "批量编辑预览"), text("> Cancel", "> 取消"), "重试组", "重叠, 新增")
			if !reflect.DeepEqual(entries(t, env.store), before) {
				t.Fatal("预览修正后的批次提前写入了草稿")
			}
			d.typeText("y")
			d.expect(text("Entries updated: 2", "已批量保存 2 个条目的变更。"))
			quit()

			for i, got := range entries(t, env.store) {
				want := before[i]
				switch got.ID {
				case front.ID:
					want.Group, want.Tags = "重试组", []string{"保留", "legacy", "重叠", "新增"}
				case back.ID:
					want.Group, want.Tags = "重试组", []string{"重叠", "新增"}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("%s: 修正冲突后丢失草稿或改错了标签", got.ID)
				}
			}
		})
	}
}

type tuiBatchSaveFailure struct{ environment.Directory }

func (tuiBatchSaveFailure) EditBatch([]environment.MetadataChange) error {
	return errors.New("private-storage-path/fixture.db: SQLite details")
}

func TestTUIBatchEditConflictRetainsChecks(t *testing.T) {
	for _, name := range []string{"changed-since-check", "deleted-after-preview", "store-failure"} {
		t.Run(name, func(t *testing.T) {
			env, front, back, files := batchEditFixture(t)
			a := testApp(env, i18n.English)
			if name == "store-failure" {
				a.directory = tuiBatchSaveFailure{a.directory}
			}
			d, quit := startTestUI(t, a)
			d.resize(60, 28)
			batchCheckSameName(d)
			d.expect("2 checked")
			batchFilterGroup(d, "Filter by exact group")
			d.expect("1 hidden by filters")
			if name == "changed-since-check" {
				updated := back.Metadata()
				updated.Name = "Renamed externally"
				if err := a.directory.Edit(back, updated); err != nil {
					t.Fatal(err)
				}
				var reloadErr error
				d.ui.screen.QueueUpdateDraw(func() { reloadErr = d.ui.reload(nil) })
				if reloadErr != nil {
					t.Fatal(reloadErr)
				}
			}
			d.typeText("E")
			d.expect("Batch edit · Group")
			d.press(tcell.KeyEnter)
			d.expect("Add tags")
			d.press(tcell.KeyEnter)
			d.expect("Remove tags")
			d.typeText("legacy")
			d.press(tcell.KeyEnter)
			d.expect("Batch edit preview", "Save changes to 1 of 2 checked entries", "> Cancel", front.ID, back.ID, "Changes: None")
			d.forbid("Renamed externally")
			if name == "deleted-after-preview" {
				invoke(t, "y\n", "rm", back.ID)
			}
			before := entries(t, env.store)
			d.typeText("y")
			switch name {
			case "changed-since-check":
				d.expect("Management info changed since the entries", "Press X in the catalog")
			case "deleted-after-preview":
				d.expect("selected entry no longer exists", "Press X in the catalog")
			case "store-failure":
				d.expect("Could not save changes.", "Check the library before")
				d.forbid("private-storage-path", "SQLite details")
			}
			d.press(tcell.KeyEscape)
			d.expect("2 checked", "Group: frontend")
			if name == "deleted-after-preview" {
				d.expect("1 missing", "0 hidden by filters")
				d.typeText("E")
				d.expect("Checked entries missing. Press X and check again.")
				d.forbid("Batch edit · Group")
			}
			d.typeText("X")
			d.expect("Group: frontend")
			d.forbid("[ ]")
			d.forbid("2 checked", "1 missing")
			quit()
			if !reflect.DeepEqual(before, entries(t, env.store)) {
				t.Fatal("失败的批次写入了管理信息")
			}
			for _, entry := range before {
				if data, err := os.ReadFile(env.store.Path(entry.ID)); err != nil || !bytes.Equal(data, files[entry.ID]) {
					t.Fatalf("%s: 失败后配置字节发生变化: %v", entry.ID, err)
				}
			}
		})
	}
}
