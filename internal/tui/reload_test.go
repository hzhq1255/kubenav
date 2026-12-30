package tui

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestBatchWriteAndReloadFailureRequiresFreshCatalog(t *testing.T) {
	env, front, _, _ := batchEditFixture(t)
	a := testApp(env, locale.English)
	d, quit := startTestUI(t, a)
	batchCheckSameName(d)
	d.expect("2 checked")
	d.typeText("E")
	d.expect("Batch edit · Group")
	d.press(tcell.KeyEnter)
	d.expect("Add tags")
	d.press(tcell.KeyEnter)
	d.expect("Remove tags")
	d.typeText("legacy")
	d.press(tcell.KeyEnter)
	d.expect("Batch edit preview", "> Cancel")
	before := entries(t, env.store)
	d.ui.screen.QueueUpdate(func() {
		d.ui.backend.Directory = failedProbeReload{tuiBatchSaveFailure{a.directory}}
	})
	d.typeText("y")
	d.expect("Could not save changes.", "Could not reload the library")
	d.forbid("private-storage-path", "private-reload-path")
	d.press(tcell.KeyEscape)
	d.typeText("EX")
	d.expect("Enter Reload", "2 checked")
	d.forbid("Batch edit · Group")
	d.press(tcell.KeyEnter)
	d.expect("Could not reload the library")
	d.forbid("private-reload-path")
	d.press(tcell.KeyEscape)
	d.expect("Enter Reload")
	if !reflect.DeepEqual(before, entries(t, env.store)) {
		t.Fatal("失败的批次不应改变条目")
	}

	updated := front.Metadata()
	updated.Name = "Changed while offline"
	if err := a.directory.Edit(front, updated); err != nil {
		t.Fatal(err)
	}
	before = entries(t, env.store)
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = a.directory })
	d.press(tcell.KeyEnter)
	d.expect("Changed while offline", "2 checked", "E Batch edit")
	d.typeText("X")
	d.expect("Enter Details")
	quit()
	if !reflect.DeepEqual(before, entries(t, env.store)) {
		t.Fatal("重读目录不应重放失败的写入")
	}
}

func TestReloadRetainsFocusAndResult(t *testing.T) {
	env, _, _ := importListFixtures(t)
	t.Setenv("NO_COLOR", "")
	a := testApp(env, locale.SimplifiedChinese)
	d, quit := startTestUI(t, a)
	d.expect("Alpha", "Beta")
	d.ui.screen.QueueUpdate(func() {
		id := d.ui.rows[1].ID
		d.ui.backend.Directory = failedProbeReload{a.directory}
		d.ui.runTask("Import", func() (tuiOutcome, error) {
			return tuiOutcome{reload: true, focus: []string{id},
				notice: presentation.Note{Text: "已保存 1 个条目", Role: presentation.Success}}, nil
		})
	})
	d.expect("无法重新读取配置库", "已保存 1 个条目")
	if text, _ := d.snapshot(); strings.Count(text, "已保存 1 个条目") != 1 {
		t.Fatal("成功提示应只显示一次")
	}
	d.forbid("操作未完成", "private-reload-path")
	d.press(tcell.KeyEscape)
	for _, width := range []int{36, 60, 80, 120} {
		d.resize(width, 24)
		d.expect("Enter 重读", "q 退出")
		if _, colored := d.snapshot(); colored {
			t.Fatal("NO_COLOR 下重读提示不应着色")
		}
	}
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = a.directory })
	d.press(tcell.KeyEnter)
	d.expect(">   Beta")
	d.forbid("Enter 重读")
	quit()
}

type failedRestoreInstall struct{ backup.Transfer }

func (failedRestoreInstall) Restore(_, _ string, confirm func(backup.RestorePreview) error) (string, error) {
	if err := confirm(backup.RestorePreview{}); err != nil {
		return "target", err
	}
	return "target", errors.New("install failed")
}

func openRestorePreview(d uiDriver, path, target string) {
	d.t.Helper()
	d.typeText("r")
	d.expect("Backup input path")
	d.typeText(path)
	d.press(tcell.KeyEnter)
	d.expect("Destination library")
	d.typeText(target)
	d.press(tcell.KeyEnter)
	d.expect("Restore preview")
}

func TestRestoreInstallFailureReloadsCatalog(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.transfer = failedRestoreInstall{a.transfer}
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = failedProbeReload{a.directory} })
	openRestorePreview(d, "archive", "")
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	d.forbid("Could not reload the library")
	d.press(tcell.KeyLeft, tcell.KeyDown)
	d.expect("Enter Open")
	openRestorePreview(d, "archive", "")
	d.typeText("y")
	d.expect("operation failed", "Could not reload the library")
	d.forbid("install failed")
	d.press(tcell.KeyEscape)
	d.expect("Enter Reload")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = a.directory })
	d.press(tcell.KeyEnter)
	d.expect("Enter Open")
	d.press(tcell.KeyRight)
	d.expect("Enter Details")
	quit()
}

func TestRestoreSuccessVisibleAfterReloadFailure(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	bundle, err := a.transfer.Backup(filepath.Join(env.home, "backup.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(env.home, strings.Repeat("long-", 14)+"target")
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = failedProbeReload{a.directory} })
	openRestorePreview(d, bundle, target)
	d.resize(60, 12)
	d.typeText("y")
	d.expect("Restored library:", "Could not reload the library")
	d.forbid("Could not complete restore")
	d.resize(80, 20)
	d.expect("Restored library:", "Could not reload the library")
	text, _ := d.snapshot()
	compact := strings.NewReplacer(" ", "", "│", "", "\n", "").Replace(text)
	if !strings.Contains(compact, strings.ReplaceAll(target, " ", "")) {
		t.Fatalf("重读错误遮蔽恢复路径：\n%s", text)
	}
	d.resize(120, 34)
	d.expect("Restored library:", "Could not reload the library")
	d.press(tcell.KeyEscape)
	d.expect("Enter Reload")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = a.directory })
	d.press(tcell.KeyEnter)
	d.expect("Enter Details")
	d.forbid("Enter Reload", "Context details")
	quit()
	store, err := storage.New(target)
	if err != nil || len(entries(t, store)) != 2 {
		t.Fatalf("未恢复到目标库：%v", err)
	}
}
