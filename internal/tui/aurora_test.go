package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func TestAuroraReadOnlyPanels(t *testing.T) {
	env := isolate(t)
	path := env.home + "/alpha.yaml"
	put(t, path, config("https://example.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "华东[red]", path)
	invoke(t, "", "use", "华东[red]")
	d, _ := startTestUI(t, testApp(env, i18n.English))
	d.resize(60, 18)
	d.typeText("?")
	d.expect("01  Navigation")
	d.forbid("Tab / ← →")
	d.resize(120, 36)
	d.expect("01  Navigation", "04  Batch selection", "g / s / x", "06  Close and quit", "Tab / ← →")
	screen, _ := d.snapshot()
	if !strings.Contains(strings.Split(strings.Split(screen, "01  Navigation")[1], "\n")[0], "04  Batch selection") {
		t.Fatal(screen)
	}
	d.resize(60, 18)
	d.expect("01  Navigation", "Enter")
	d.forbid("Tab / ← →")
	d.press(tcell.KeyEnd)
	d.expect("06  Close and quit")
	d.press(tcell.KeyEscape)
	d.resize(80, 35)
	d.press(tcell.KeyEnter)
	d.expect("华东[red]", "01  Entry metadata", "02  Kubernetes target", "03  Configuration sources", "04  Probe history")
	d.press(tcell.KeyEscape)
	d.typeText("c")
	d.expect("01  Active scope", "02  Kubernetes target", "03  Configuration sources")
}

func TestAuroraDirectory(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"Alpha", "Alpine"} {
		path := env.home + "/" + name + ".yaml"
		put(t, path, config("https://"+name+".invalid", "synthetic"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	d, quit := startTestUI(t, testApp(env, i18n.English))
	defer quit()
	d.ui.screen.QueueUpdateDraw(func() { d.ui.theme.plain = false; d.ui.query = "ap"; d.ui.renderRows(nil) })
	d.expect("Alpha", "Alpine")
	d.resize(273, 56)
	d.expect(strings.Repeat(" ", 13)+"◆ KubeNav", "╭─", "│ / ap", "◇ Selected context: Alpha")
	frame, _ := d.snapshot()
	before, content, _ := strings.Cut(frame, "◆ KubeNav")
	if strings.Count(before, "\n") != 10 || strings.Count(strings.Split(content, "◇ Selected context")[0], "\n") > 23 {
		t.Errorf("高屏短目录应整体下移，摘要仍靠近列表：%s", frame)
	}
	d.resize(120, 34)
	check := func() {
		d.ui.screen.QueueUpdate(func() {
			x, y, width, _ := d.ui.table.GetInnerRect()
			row, _ := d.ui.table.GetSelection()
			style := func(col, line int) tcell.Style { _, _, st, _ := d.screen.GetContent(x+col, y+line); return st }
			for _, col := range []int{0, 3, width - 1} {
				if _, bg, _ := style(col, row).Decompose(); bg != tcell.GetColor(presentation.RowBackground) {
					t.Errorf("焦点底色缺失 %d", col)
				}
				if _, bg, _ := style(col, 3-row).Decompose(); bg != tcell.ColorDefault {
					t.Errorf("非焦点行残留 %d", col)
				}
			}
			for i := range 3 {
				st := style(5+i, row)
				fg, _, attr := st.Decompose()
				if (st != st.Underline(false)) != (i != 1) || attr&tcell.AttrBold == 0 {
					t.Errorf("名称字形 %d: %v", i, st)
				}
				if (fg == tcell.GetColor(presentation.MatchColor)) != (i != 1) {
					t.Errorf("模糊搜索命中 %d: %v", i, fg)
				}
			}
		})
	}
	check()
	d.press(tcell.KeyDown)
	d.expect(">   Alpine")
	check()
	d.ui.screen.QueueUpdate(func() {
		for _, size := range [][2]int{{35, 12}, {36, 11}} {
			d.screen.SetSize(size[0], size[1])
			if !d.ui.belowMinimum() {
				t.Errorf("重绘前未识别过小尺寸 %v", size)
			}
		}
		d.screen.SetSize(120, 34)
	})
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
		for _, scope := range []string{"u: global", "u: session", "u: blocked"} {
			d.ui.screen.QueueUpdateDraw(func() { d.ui.backend.Lang = lang; d.ui.switchScope = lang.Text(scope); d.ui.renderRows(nil) })
			for _, width := range []int{36, 42, 43, 71, 72, 111, 112} {
				d.resize(width, 12)
				d.expect(lang.Text(scope))
			}
		}
	}
	d.resize(120, 34)
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Lang = i18n.English })
	d.ui.screen.QueueUpdateDraw(func() { d.ui.query = "absent"; d.ui.renderRows(nil) })
	d.expect("No contexts match")
	d.press(tcell.KeyDown, tcell.KeyPgDn)
	d.ui.screen.QueueUpdate(func() {
		x, y, _, h := d.ui.table.GetInnerRect()
		for i := range h {
			_, _, style, _ := d.screen.GetContent(x, y+i)
			if _, bg, _ := style.Decompose(); bg != tcell.ColorDefault {
				t.Errorf("空目录第 %d 行存在焦点", i)
			}
		}
	})
	d.typeText("x")
	d.expect("2 contexts")
	d.press(tcell.KeyHome)
	d.press(tcell.KeyDown)
	d.expect("◇ Selected context: Alpine")
}

func TestExternalDefaultChange(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := env.home + "/" + name + ".yaml"
		put(t, path, config("https://"+name+".invalid", "synthetic"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("Global default: Outside")
	invoke(t, "", "use", "beta")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Context details", "Global default: yes")
	d.press(tcell.KeyEscape)
	d.expect("Global default: beta")
	invoke(t, "", "use", "alpha")
	d.typeText("u")
	d.expect("Global default: alpha", "Default changed")
	d.typeText("u")
	d.expect("Global default: beta")
	d.press(tcell.KeyEnter)
	d.expect("Context details", "Global default: yes")
	invoke(t, "", "use", "alpha")
	d.press(tcell.KeyEscape)
	d.expect("Global default: alpha")
	path := env.home + "/gamma.yaml"
	put(t, path, config("https://gamma.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "gamma", path)
	invoke(t, "", "use", "gamma")
	d.press(tcell.KeyUp)
	d.expect("Global default: Not in this catalog snapshot")
	quit()
}

func TestSidebarDoesNotDispatchCatalogActions(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := env.home + "/" + name + ".yaml"
		put(t, path, config("https://"+name+".invalid", "synthetic"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	invoke(t, "", "use", "beta")
	d, quit := startTestUI(t, testApp(env, i18n.English))
	defer quit()
	d.expect(">   alpha")
	d.press(tcell.KeyLeft, tcell.KeyDown)
	d.expect("> a")
	d.ui.screen.QueueUpdateDraw(func() {
		for _, key := range "uedFp" {
			d.ui.key(tcell.NewEventKey(tcell.KeyRune, key, tcell.ModNone))
			if d.ui.busy || d.ui.dialogKey != nil || !d.ui.sidebar.HasFocus() {
				t.Errorf("侧栏误触目录操作 %c", key)
				break
			}
		}
	})
	if !strings.HasPrefix(invoke(t, "", "current", "--prompt"), "beta\n") {
		t.Fatal("侧栏按键改变默认环境")
	}
	d.press(tcell.KeyRight)
	d.typeText("u")
	d.expect("Global default: alpha")
}

func TestSwitchDuringRepeatedResize(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := env.home + "/" + name + ".yaml"
		put(t, path, config("https://"+name+".invalid", "synthetic"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	invoke(t, "", "use", "alpha")
	d, quit := startTestUI(t, testApp(env, i18n.English))
	defer quit()
	d.expect("Global default: alpha")
	d.typeText("/beta")
	d.press(tcell.KeyEnter)
	d.expect(">   beta")
	d.resize(120, 16)
	d.expect("Search: beta", ">   beta")
	d.resize(120, 24)
	d.expect("/ beta", ">   beta")
	d.forbid("Search: beta")
	d.resize(35, 12)
	d.expect("Enlarge")
	d.resize(120, 24)
	d.expect(">   beta")
	for _, elapsed := range []time.Duration{0, time.Second} {
		d.ui.screen.QueueUpdateDraw(func() {
			// 两种调度：后台任务开始时仍需等待，或已过等待期。
			d.ui.restoredAt = time.Now().Add(-elapsed)
			d.ui.key(tcell.NewEventKey(tcell.KeyRune, 'u', tcell.ModNone))
			// 第二次尺寸通知晚于按键，且在复核前已经恢复。
			d.ui.resize(36, 11)
			d.ui.resize(120, 24)
		})
		d.expect("Cancelled.", "Global default: alpha")
	}
	d.typeText("u")
	d.expect("Global default: beta")
}

func TestAuroraTagBoundaries(t *testing.T) {
	theme := tuiTheme{}
	for _, query := range []string{"ae", "be"} {
		got := theme.tags("alpha, beta", []string{"alpha", "beta"}, []string{query})
		if strings.Contains(got, presentation.MatchColor) != (query == "be") || tview.TaggedStringWidth(got) != 11 {
			t.Errorf("%s: %q", query, got)
		}
	}
}
