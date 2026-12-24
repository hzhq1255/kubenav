package terminal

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
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/managed"
)

type repairRecheckErrorDirectory struct {
	directory.Directory
	err error
}

func (d repairRecheckErrorDirectory) Item(string) (directory.Item, error) {
	return directory.Item{}, d.err
}

func TestTUIRepairRecheckErrorsAreRedacted(t *testing.T) {
	const privatePath = "/fixture-private/repair-recheck.yaml"
	readFailure := errors.New("permission denied")
	for _, tc := range []struct {
		name, heading, want string
		lang                language
		cause               error
	}{
		{"en", "Could not complete repair entry", "cannot check the selected entry for repair", english, readFailure},
		{"zh-CN", "操作未完成：修复条目", "无法检查所选条目是否需要修复。", simplifiedChinese, readFailure},
		{"wrapped-missing", "操作未完成：修复条目", "所选条目已不存在。", simplifiedChinese, managed.ErrEntryMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, entry, _ := repairCLIFixture(t)
			a := testApp(env, tc.lang)
			a.directory = repairRecheckErrorDirectory{a.directory, fmt.Errorf("open %s: %w", privatePath, tc.cause)}
			var plans atomic.Int32
			a.repairer = repairerFunc(func(context.Context, string, string) (importconfig.RepairPlan, error) {
				plans.Add(1)
				return nil, errors.New("unexpected repair plan")
			})
			d, quit := startTestUI(t, a)
			repairKey := a.lang.text("F Repair")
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
			d.forbid(a.lang.text("Repair · local kubeconfig"), a.lang.text("Repair preview"))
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

			d, quit := startTestUI(t, testApp(env, english))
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
