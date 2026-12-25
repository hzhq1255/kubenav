package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
)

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
