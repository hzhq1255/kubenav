package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type tuiGatedEditDirectory struct {
	environment.Directory
	read, write <-chan error
}

func (d tuiGatedEditDirectory) Item(id string) (environment.Item, error) {
	if err := <-d.read; err != nil {
		return environment.Item{}, err
	}
	return d.Directory.Item(id)
}

func (d tuiGatedEditDirectory) Edit(original model.Entry, updated model.Metadata) error {
	if err := <-d.write; err != nil {
		return err
	}
	return d.Directory.Edit(original, updated)
}

func TestEditFooter(t *testing.T) {
	for _, want := range []struct {
		lang                                              i18n.Language
		keys, management, next, preview, saved, cancelled string
	}{
		{i18n.English, "Enter Details  / Search  ? Help", "Management info", "Tab / Enter Next", "Edit preview", "Management info saved", "Cancelled."},
		{i18n.SimplifiedChinese, "Enter 详情  / 搜索  ? 帮助", "管理信息", "Tab / Enter 下一项", "编辑预览", "已保存管理信息", "已取消。"},
	} {
		lang := want.lang
		env, _, _ := importListFixtures(t)
		t.Setenv("NO_COLOR", "")
		d, quit := startTestUI(t, testApp(env, lang))
		keys := want.keys
		for _, save := range []bool{false, true} {
			d.expect(keys)
			d.typeText("e")
			d.expect(want.management)
			d.press(tcell.KeyTab)
			d.typeText("研发")
			for _, width := range []int{60, 80, 120, 60} {
				d.resize(width, 16)
				d.expect("platform研发", want.next)
				d.forbid("Enter Details", "/ Search", "? Help", "Enter 详情", "/ 搜索", "? 帮助")
			}
			if save {
				d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
				d.expect(want.preview)
				d.typeText("y")
				d.expect(want.saved)
			} else {
				d.press(tcell.KeyEscape)
				d.expect(want.cancelled)
			}
			d.press(tcell.KeyDown)
			d.expect(keys, ">   Beta")
			d.press(tcell.KeyUp)
		}
		quit()
	}
}

func TestTUIEditBusyNotice(t *testing.T) {
	for _, tc := range []struct {
		lang                               i18n.Language
		code, reading, writing, cancelOp   string
		form, name, group, preview, cancel string
		cancelled, saved, failure, missing string
	}{
		{i18n.SimplifiedChinese, "zh-CN", "正在读取…", "正在写入变更…", "Esc 取消操作",
			"管理信息", "> 名称：", "> 分组：", "编辑预览", "> 取消",
			"已取消。", "已保存管理信息", "操作未完成：编辑", "所选条目已不存在。"},
		{i18n.English, "en", "Reading…", "Writing changes…", "Esc Cancel operation",
			"Management info", "> Name: ", "> Group: ", "Edit preview", "> Cancel",
			"Cancelled.", "Management info saved", "Could not complete edit", "selected entry no longer exists"},
	} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%dx16", tc.code, width), func(t *testing.T) {
				env := isolate(t)
				t.Setenv("NO_COLOR", "")
				const name, group = "实验", "研发e\u0301"
				path := filepath.Join(env.home, "edit.yaml")
				put(t, path, config("https://edit.example.invalid", "synthetic"))
				invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
				original := entries(t, env.store)[0]

				read, write := make(chan error, 1), make(chan error, 1)
				a := testApp(env, tc.lang)
				a.directory = tuiGatedEditDirectory{a.directory, read, write}
				d, quit := startTestUI(t, a)
				defer close(read)
				defer close(write)
				d.resize(width, 16)
				const focusedRow = ">   " + name
				d.expect(focusedRow)

				checkGroup := func(want string) {
					t.Helper()
					got := entries(t, env.store)
					if len(got) != 1 || got[0].ID != original.ID || got[0].Digest != original.Digest {
						t.Fatal("edit changed the entry identity or configuration")
					}
					if got[0].Group != want {
						t.Fatalf("group = %q, want %q", got[0].Group, want)
					}
				}
				startRead := func() {
					d.typeText("e")
					d.expect(tc.reading)
					d.forbid(tc.form, tc.writing)
				}
				editGroup := func() {
					startRead()
					read <- nil
					d.expect(tc.form, tc.name+name)
					d.forbid(tc.reading, tc.writing, tc.cancelOp)
					d.press(tcell.KeyTab)
					d.typeText(group)
					d.expect(tc.group + group)
					d.forbid(tc.reading, tc.writing, tc.cancelOp)
					d.ui.screen.QueueUpdate(func() {
						if !d.ui.busy {
							t.Error("task stopped excluding other actions while editing")
						}
					})
				}
				previewGroup := func() {
					editGroup()
					d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
					d.expect(tc.preview, tc.cancel)
					checkGroup("")
				}

				editGroup()
				d.press(tcell.KeyEscape)
				d.expect(tc.cancelled, focusedRow)
				d.forbid(tc.reading, tc.writing, tc.saved)
				checkGroup("")

				previewGroup()
				d.press(tcell.KeyEnter)
				d.expect(tc.cancelled, focusedRow)
				d.forbid(tc.reading, tc.writing, tc.saved)
				checkGroup("")

				previewGroup()
				d.typeText("y")
				d.expect(tc.writing)
				d.forbid(tc.reading, tc.cancelOp, tc.saved)
				checkGroup("")
				write <- nil
				d.expect(tc.saved, focusedRow)
				d.forbid(tc.reading, tc.writing)
				checkGroup(group)

				startRead()
				read <- environment.ErrEntryMissing
				d.expect(tc.failure, tc.missing)
				d.forbid(tc.reading, tc.writing, tc.saved, tc.form)
				d.press(tcell.KeyEscape)
				d.expect(focusedRow)
				d.forbid(tc.failure, tc.reading, tc.writing)
				checkGroup(group)
				quit()
			})
		}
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
	a := testApp(env, i18n.English)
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
	d.expect("Could not complete global switch", "operation failed", "Enter / Esc Close")
	d.forbid("fixture write failure")
	d.forbid("select the target again")
	d.press(tcell.KeyEnter)
	d.expect(">   fixture", "Enter Details")
	quit()
}
