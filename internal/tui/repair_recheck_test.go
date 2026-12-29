package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
)

type repairRecheckErrorDirectory struct {
	environment.Directory
	err error
}

func (d repairRecheckErrorDirectory) Item(string) (environment.Item, error) {
	return environment.Item{}, d.err
}

func TestTUIRepairRecheckErrorsAreRedacted(t *testing.T) {
	const privatePath = "/fixture-private/repair-recheck.yaml"
	readFailure := errors.New("permission denied")
	for _, tc := range []struct {
		name, heading, want string
		lang                locale.Language
		cause               error
	}{
		{"en", "Could not complete repair entry", "cannot check the selected entry for repair", locale.English, readFailure},
		{"zh-CN", "操作未完成：修复条目", "无法检查所选条目是否需要修复。", locale.SimplifiedChinese, readFailure},
		{"wrapped-missing", "操作未完成：修复条目", "所选条目已不存在。", locale.SimplifiedChinese, environment.ErrEntryMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, entry, _ := repairCLIFixture(t)
			a := testApp(env, tc.lang)
			a.directory = repairRecheckErrorDirectory{a.directory, fmt.Errorf("open %s: %w", privatePath, tc.cause)}
			var plans atomic.Int32
			a.repairer = repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
				plans.Add(1)
				return nil, errors.New("unexpected repair plan")
			})
			d, quit := startTestUI(t, a)
			repairKey := a.lang.Text("F Repair")
			d.expect(repairKey)
			d.typeText("F")
			d.expect(tc.heading)
			frame, _ := d.snapshot()
			if strings.Contains(frame, "fixture-private") {
				t.Error("修复重查失败泄露了下游路径")
			}
			if !strings.Contains(frame, tc.want) {
				t.Errorf("修复重查失败缺少安全提示 %q", tc.want)
			}
			d.forbid(a.lang.Text("Repair · local kubeconfig"), a.lang.Text("Repair preview"))
			d.press(tcell.KeyEscape)
			quit()
			if plans.Load() != 0 {
				t.Error("重查失败不应进入修复计划")
			}
			assertRepairTestFile(t, env.store.Path(entry.ID), repairTestBroken)
			assertRepairTestNoRescue(t, env.store.RootPath())
		})
	}
}

func TestTUIRepairRecheckUpdatesStaleCatalog(t *testing.T) {
	for _, action := range []string{"restored", "deleted"} {
		t.Run(action, func(t *testing.T) {
			env := isolate(t)
			for _, name := range []string{"first", "second"} {
				source := filepath.Join(env.home, name+".yaml")
				put(t, source, strings.ReplaceAll(config("https://"+name+".example.invalid", "synthetic-"+name), "shared", name))
				invoke(t, "y\n", "import", "--no-edit", "--name", "alpha", source)
			}
			list := entries(t, env.store)
			twin, target := list[0], list[1]
			twinPath, targetPath := env.store.Path(twin.ID), env.store.Path(target.ID)
			twinBefore, err := os.ReadFile(twinPath)
			if err != nil {
				t.Fatal(err)
			}
			targetBefore, err := os.ReadFile(targetPath)
			if err != nil {
				t.Fatal(err)
			}
			put(t, targetPath, repairTestBroken)

			d, quit := startTestUI(t, testApp(env, locale.English))
			d.expect("alpha [1]", "alpha [2]", "invalid config")
			d.press(tcell.KeyDown)
			d.expect(">   alpha [2]", "Context: "+target.Context, "F Repair")
			// 删除也要求受管文件有效；先在外部恢复，但不刷新 TUI 的旧画面。
			put(t, targetPath, string(targetBefore))
			if action == "restored" {
				// 同名条目之前插入一行，防止目录刷新按旧行号选中另一条。
				source := filepath.Join(env.home, "new.yaml")
				put(t, source, config("https://new.example.invalid", "synthetic-new"))
				invoke(t, "y\n", "import", "--no-edit", "--name", "aardvark", source)
			} else {
				invoke(t, "y\n", "rm", target.ID)
			}
			d.typeText("F")

			var wantCount, wantFocus, wantContext string
			if action == "restored" {
				d.expect("Repair is only for damaged entries.")
				d.press(tcell.KeyRight) // 清掉状态提示，重新显示当前条目的可用键。
				wantCount, wantFocus, wantContext = "3/3 contexts", ">   alpha [2]", target.Context
			} else {
				d.expect("selected entry no longer exists", "Enter / Esc Close")
				d.press(tcell.KeyEscape)
				wantCount, wantFocus, wantContext = "1/1 contexts", ">   alpha", twin.Context
			}
			d.expect("Enter Details")
			frame, _ := d.snapshot()
			for _, want := range []string{wantCount, wantFocus, "Context: " + wantContext} {
				if !strings.Contains(frame, want) {
					t.Errorf("修复重查后目录未显示 %q", want)
				}
			}
			for _, stale := range []string{"invalid config", "F Repair", "Repair · local kubeconfig"} {
				if strings.Contains(frame, stale) {
					t.Errorf("修复重查后目录仍显示 %q", stale)
				}
			}
			if action == "deleted" && strings.Contains(frame, "alpha [2]") {
				t.Error("修复重查后目录仍显示已删除的同名条目")
			}
			quit()

			assertRepairTestFile(t, twinPath, string(twinBefore))
			if action == "restored" {
				assertRepairTestFile(t, targetPath, string(targetBefore))
			} else if _, err := os.Stat(targetPath); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("已删除条目的文件不应被修复重查恢复：%v", err)
			}
			assertRepairTestNoRescue(t, env.store.RootPath())
		})
	}
}

func TestTUIRepairStaleCommitRefreshesCatalogWithoutReplacingSameName(t *testing.T) {
	unsetShellMarker(t)
	env := isolate(t)
	a := testApp(env, locale.English)
	importEntry := func(name, source, data string) string {
		t.Helper()
		put(t, source, data)
		invoke(t, "y\n", "import", "--no-edit", "--name", name, source)
		id, err := a.exact(name)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	readFile := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	alpha := importEntry("alpha", filepath.Join(env.home, "alpha.yaml"), config("https://alpha.example.invalid", "synthetic-alpha"))
	invoke(t, "", "use", alpha)
	controlPath := env.store.Path(alpha)
	controlBefore := readFile(controlPath)

	source := filepath.Join(env.home, "gamma.yaml")
	original := strings.ReplaceAll(config("https://gamma.example.invalid", "synthetic-gamma"), "shared", "gamma")
	oldID := importEntry("gamma", source, original)
	oldPath := env.store.Path(oldID)
	oldBefore := readFile(oldPath)
	put(t, oldPath, repairTestBroken)

	d, quit := startTestUI(t, a)
	d.expect("2/2 contexts", "invalid config")
	d.press(tcell.KeyDown)
	d.expect(">   gamma", "F Repair")
	d.typeText("F")
	d.expect("Repair · local kubeconfig")
	d.typeText(source)
	d.press(tcell.KeyEnter)
	d.expect("Repair preview", "ID: "+oldID, "> Cancel", "[y/N]")

	// 锁内删除要求文件有效。预览出现后，在另一入口恢复、删除并用同名同 context 重建。
	put(t, oldPath, oldBefore)
	invoke(t, "y\n", "rm", oldID)
	replacement := strings.ReplaceAll(config("https://replacement.example.invalid", "synthetic-replacement"), "shared", "gamma")
	replacement = strings.Replace(replacement, "namespace: team", "namespace: replacement", 1)
	newID := importEntry("gamma", filepath.Join(env.home, "replacement.yaml"), replacement)
	if newID == oldID {
		t.Fatal("同名重建必须产生新 ID")
	}
	newPath := env.store.Path(newID)
	newBefore := readFile(newPath)

	d.typeText("y")
	d.expect("Could not complete repair entry", "cannot commit repair", "Enter / Esc Close")
	d.forbid("Repaired entry", "synthetic-gamma", "synthetic-replacement")
	d.press(tcell.KeyEscape)
	d.expect("Enter Details")
	frame, _ := d.snapshot()
	if !strings.Contains(frame, "replacement") {
		t.Error("关闭修复失败提示后，目录未显示同名新条目")
	}
	for _, stale := range []string{"invalid config", "F Repair"} {
		if strings.Contains(frame, stale) {
			t.Errorf("关闭修复失败提示后，目录仍显示旧条目的 %q", stale)
		}
	}
	quit()

	assertRepairTestFile(t, controlPath, controlBefore)
	assertRepairTestFile(t, newPath, newBefore)
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("旧预览不应恢复已删除条目的文件：%v", err)
	}
	assertRepairTestNoRescue(t, env.store.RootPath())
}

func TestTUIRepairRechecksSelectedIDAfterExternalDamage(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	for _, name := range []string{"first", "second"} {
		source := filepath.Join(env.home, name+".yaml")
		put(t, source, strings.ReplaceAll(config("https://"+name+".example.invalid", "synthetic-"+name), "shared", name))
		invoke(t, "y\n", "import", "--no-edit", "--name", "alpha", source)
	}
	list := entries(t, env.store)
	twin, target := list[0], list[1]
	managed := env.store.Path(target.ID)
	twinPath := env.store.Path(twin.ID)
	twinBefore, err := os.ReadFile(twinPath)
	if err != nil {
		t.Fatal(err)
	}

	d, quit := startTestUI(t, testApp(env, locale.SimplifiedChinese))
	d.resize(80, 28)
	d.expect("alpha [1]", "alpha [2]")
	d.press(tcell.KeyDown)
	d.expect(">   alpha [2]", "上下文："+target.Context)
	d.forbid("配置无效")

	// 目录仍在旧画面；外部写坏所选 YAML，并插入排在两条同名前面的条目。
	put(t, managed, repairTestBroken)
	inserted := filepath.Join(env.home, "new.yaml")
	put(t, inserted, config("https://new.example.invalid", "synthetic-new"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "aardvark", inserted)

	d.typeText("F")
	d.expect("修复 · 本地 kubeconfig", "Esc 取消")
	assertTUIBackdropFooterEmpty(t, d, "等待修复路径")
	d.typeText(filepath.Join(env.home, target.Context+".yaml"))
	d.press(tcell.KeyEnter)
	d.expect("修复预览", target.ID, "上下文："+target.Context, "> 取消", "[y/N]")
	assertTUIBackdropFooterEmpty(t, d, "等待确认修复预览")
	d.forbid(twin.ID)
	if _, colored := d.snapshot(); colored {
		t.Error("NO_COLOR 下的修复预览不应显示自定义颜色")
	}
	d.press(tcell.KeyEscape)
	d.expect("已取消。")
	quit()

	assertRepairTestFile(t, managed, repairTestBroken)
	assertRepairTestFile(t, twinPath, string(twinBefore))
	assertRepairTestNoRescue(t, env.store.RootPath())
}

func TestTUIRepairRejectsEntryMadeHealthyAfterOpening(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	managed := env.store.Path(entry.ID)
	valid, err := os.ReadFile(candidate)
	if err != nil {
		t.Fatal(err)
	}

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("invalid config", "F Repair")
	// 不重开界面：磁盘已恢复完好，屏幕仍显示旧的损坏状态。
	put(t, managed, string(valid))
	d.typeText("F")
	d.expect("Repair is only for damaged entries.")
	d.forbid("Repair · local kubeconfig", "Repair preview")
	quit()

	assertRepairTestFile(t, managed, string(valid))
	assertRepairTestNoRescue(t, env.store.RootPath())
}
