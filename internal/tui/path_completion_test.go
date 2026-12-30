package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
)

func TestTUIUsesSharedLocalImportPathSlot(t *testing.T) {
	env := isolate(t)
	// 串行替换扫描器，保留两个生产入口各自获取补全器的路径。
	shared := completion.LocalPathCompleter()
	original := *shared
	defer func() { *shared = original }()
	started, release, finished := make(chan string, 1), make(chan struct{}), make(chan struct{})
	*shared = *completion.NewPathCompleter(func(_ context.Context, value string) completion.PathCompletion {
		started <- value
		<-release
		return completion.PathCompletion{Value: value}
	})
	request := shared.Start(t.Context(), "slow", func() { close(finished) })
	defer request.Discard()
	defer func() {
		close(release)
		awaitPathTest(t, finished)
	}()
	if got := awaitPathTest(t, started); got != "slow" {
		t.Fatalf("扫描路径错误: %q", got)
	}

	const busy = "A directory lookup is still running."
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyEnter)
	d.expect("Tab Complete path")
	d.typeText("local")
	d.press(tcell.KeyTab)
	d.expect("> local", busy)
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	quit()
}

func TestTUILocalImportPathCancelDuringLookup(t *testing.T) {
	env := isolate(t)
	d, quit := startTestUI(t, testApp(env, locale.English))
	started, release := make(chan string, 1), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	worker := completion.NewPathCompleter(func(_ context.Context, value string) completion.PathCompletion {
		started <- value
		<-release
		return completion.PathCompletion{Value: value + "-wrong"}
	})
	result := make(chan error, 1)
	d.ui.screen.QueueUpdateDraw(func() {
		d.ui.inputDialog("Local kubeconfig file", presentation.Note{Text: "Path:", Role: presentation.Plain}, "", worker, func(_ string, err error) { result <- err })
	})
	d.expect("Tab Complete path")
	d.typeText("old")
	d.press(tcell.KeyTab)
	if got := awaitPathTest(t, started); got != "old" {
		t.Fatal(got)
	}
	d.typeText("new")
	d.press(tcell.KeyTab)
	d.expect("> oldnew", "A directory lookup is still running.")
	d.press(tcell.KeyEscape)
	if err := awaitPathTest(t, result); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("Esc did not cancel the field while enumeration was stuck: %v", err)
	}
	d.forbid("Local kubeconfig file", "-wrong")
	unblock()
	quit()
}

func TestTUILocalImportPathPlainSelection(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyEnter)
	d.expect("Tab Complete path")
	d.typeText("abc")
	d.expect("> abc")
	d.post(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
	d.post(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
	d.expect("> abc")
	var attrs = map[rune]tcell.AttrMask{}
	d.ui.screen.QueueUpdate(func() {
		cells, width, height := d.screen.GetContents()
		for row := range height {
			for col := 0; col+4 < width; col++ {
				offset := row*width + col
				if string(cells[offset].Runes) != ">" || string(cells[offset+2].Runes) != "a" ||
					string(cells[offset+3].Runes) != "b" || string(cells[offset+4].Runes) != "c" {
					continue
				}
				for i, r := range "abc" {
					fg, bg, attr := cells[offset+2+i].Style.Decompose()
					if fg != tcell.ColorDefault || bg != tcell.ColorDefault {
						t.Errorf("%c has custom colors in NO_COLOR", r)
					}
					attrs[r] = attr
				}
			}
		}
	})
	if attrs['a']&tcell.AttrReverse != 0 || attrs['b']&tcell.AttrReverse == 0 || attrs['c']&tcell.AttrReverse == 0 {
		t.Fatalf("Shift+Left did not distinguish exactly the selected cells: %v", attrs)
	}
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	quit()
}

func TestTUILocalImportPathCompletion(t *testing.T) {
	for _, want := range []struct {
		lang                                 locale.Language
		code, tab, failed, scroll, cancelled string
	}{
		{locale.English, "English", "Tab Complete path", "Cannot list this local directory.", "Scroll matches", "Cancelled."},
		{locale.SimplifiedChinese, "中文", "Tab 补全路径", "无法列出此本地目录。", "翻看匹配项", "已取消。"},
	} {
		lang := want.lang
		t.Run(want.code, func(t *testing.T) {
			env := isolate(t)
			t.Chdir(env.home)
			t.Setenv("NO_COLOR", "")
			put(t, "团队 A/二层/配置 [red].yaml", config("https://local.invalid", "synthetic"))
			put(t, "团队 A/二层/配置 [blue].yaml", "")
			put(t, "团队 B/ignore", "")
			for name := 'C'; name <= 'L'; name++ {
				put(t, fmt.Sprintf("团队 %c/ignore", name), "")
			}
			d, quit := startTestUI(t, testApp(env, lang))
			open := func() {
				d.typeText("a")
				d.expect(lang.Text("Import source"))
				d.press(tcell.KeyEnter)
				d.expect(want.tab)
			}
			open()
			d.typeText("不存在/")
			d.press(tcell.KeyTab)
			d.expect(want.failed)
			d.press(tcell.KeyCtrlU)
			d.typeText("./团")
			d.press(tcell.KeyTab)
			for _, width := range []int{60, 80, 120} {
				d.resize(width, 24)
				d.expect(`"团队 A/"`, `"团队 B/"`, "> ./团队 ", want.scroll)
			}
			if _, colored := d.snapshot(); colored {
				d.ui.screen.QueueUpdate(func() {
					cells, width, _ := d.screen.GetContents()
					for i, cell := range cells {
						fg, bg, _ := cell.Style.Decompose()
						if fg != tcell.ColorDefault || bg != tcell.ColorDefault {
							t.Logf("custom color at %d,%d: %s fg=%s bg=%s", i%width, i/width, string(cell.Runes), fg.Name(), bg.Name())
							break
						}
					}
				})
				t.Fatal("NO_COLOR path dialog displayed custom colors")
			}
			d.press(tcell.KeyPgDn, tcell.KeyPgDn)
			d.expect(`"团队 L/"`)
			d.press(tcell.KeyEscape)
			d.expect(want.cancelled)
			open()
			d.typeText("./团队 A")
			d.press(tcell.KeyTab)
			d.expect("> ./团队 A/")
			d.typeText("二")
			d.press(tcell.KeyTab)
			d.expect("> ./团队 A/二层/")
			d.typeText("配")
			d.press(tcell.KeyTab)
			d.expect(`"配置 [red].yaml"`, `"配置 [blue].yaml"`)
			d.typeText("r")
			d.press(tcell.KeyTab)
			d.expect("> ./团队 A/二层/配置 [red].yaml")
			d.press(tcell.KeyEnter)
			d.expect(lang.Text("Management info"), "shared")
			d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
			d.expect(lang.Text("Import preview"), "> "+lang.Text("Cancel"))
			d.press(tcell.KeyEnter)
			d.expect(want.cancelled)
			quit()
			if _, err := os.Stat(env.root); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("cancel created a library: %v", err)
			}
		})
	}
}
