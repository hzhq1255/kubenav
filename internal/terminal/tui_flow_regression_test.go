package terminal

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// 用完成重绘的信号等待可见状态，不靠延时给后台任务让出执行机会。
func watchTUIFrames(d uiDriver) func(...string) (string, bool) {
	redrawn := make(chan struct{}, 1)
	d.ui.screen.QueueUpdate(func() {
		d.ui.screen.SetAfterDrawFunc(func(tcell.Screen) {
			select {
			case redrawn <- struct{}{}:
			default:
			}
		})
	})
	return func(wants ...string) (string, bool) {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			frame, _ := d.snapshot()
			found := true
			for _, want := range wants {
				found = found && strings.Contains(frame, want)
			}
			if found {
				return frame, true
			}
			select {
			case <-redrawn:
			case <-timer.C:
				return frame, false
			}
		}
	}
}

func requireTUIFrame(t *testing.T, next func(...string) (string, bool), wants ...string) {
	t.Helper()
	if frame, ok := next(wants...); !ok {
		t.Fatalf("界面未显示 %q：\n%s", wants, frame)
	}
}

func assertTUIBackdropFooterEmpty(t *testing.T, d uiDriver, stage string) {
	t.Helper()
	frame, _ := d.snapshot()
	lines := strings.Split(frame, "\n")
	if footer := strings.TrimSpace(lines[len(lines)-1]); footer != "" {
		t.Errorf("%s：弹窗下方仍有无关提示 %q", stage, footer)
	}
}

func TestTUIBatchEditQueuedInputs(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	const name = "研发 e\u0301"
	source := filepath.Join(env.home, "original.yaml")
	put(t, source, config("https://batch.example.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", "--name", name, "--tags", "keep,old", source)
	before := entries(t, env.store)

	d, quit := startTestUI(t, testApp(env, locale.SimplifiedChinese))
	next := watchTUIFrames(d)
	d.resize(60, 28)
	requireTUIFrame(t, next, ">   "+name)
	d.typeText(" ")
	requireTUIFrame(t, next, "E 批量编辑")
	d.typeText("E")
	requireTUIFrame(t, next, "批量编辑 · 分组", "Esc 取消")
	assertTUIBackdropFooterEmpty(t, d, "选择批量编辑分组")

	// 通过模拟终端的真实事件队列，在各弹窗之间不停顿地输入。
	d.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	d.screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	for _, r := range "新分组\nabc,开发\nold\n" {
		if r == '\n' {
			d.screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
		} else {
			d.screen.InjectKey(tcell.KeyRune, r, tcell.ModNone)
		}
	}
	requireTUIFrame(t, next, "批量编辑预览", "> 取消", "新分组", "keep, old", "keep, abc, 开发")
	if !reflect.DeepEqual(entries(t, env.store), before) {
		t.Error("连续输入还未显式确认就写入了配置库")
	}
	d.press(tcell.KeyEnter)
	requireTUIFrame(t, next, "已取消。", "E 批量编辑")
	quit()
	if !reflect.DeepEqual(entries(t, env.store), before) {
		t.Error("默认取消仍写入了配置库")
	}
}

func TestTUILocalImportWaitsWithoutReadingNotice(t *testing.T) {
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%d", presentation.Bilingual(lang, "en", "zh-CN"), width), func(t *testing.T) {
				env := isolate(t)
				t.Setenv("NO_COLOR", "")
				d, quit := startTestUI(t, testApp(env, lang))
				next := watchTUIFrames(d)
				d.resize(width, 16)
				requireTUIFrame(t, next, presentation.Bilingual(lang, "The library is empty", "配置库为空"))
				d.typeText("a")
				requireTUIFrame(t, next, presentation.Bilingual(lang, "Import source", "导入来源"))
				d.press(tcell.KeyEnter)
				prompt := presentation.Bilingual(lang, "Local kubeconfig path", "本地 kubeconfig 路径")
				requireTUIFrame(t, next, prompt)
				const path = "研发e\u0301.yaml"
				d.typeText(path)
				requireTUIFrame(t, next, "> "+path)
				frame, colored := d.snapshot()
				if strings.Contains(frame, presentation.Bilingual(lang, "Reading…", "正在读取…")) {
					t.Errorf("等待本地路径输入时仍显示读取中：\n%s", frame)
				}
				if colored {
					t.Errorf("NO_COLOR 下的本地路径弹窗仍使用自定义颜色：\n%s", frame)
				}
				d.press(tcell.KeyEscape)
				requireTUIFrame(t, next, presentation.Bilingual(lang, "Cancelled.", "已取消。"), presentation.Bilingual(lang, "a Import", "a 导入"))
				quit()
				if len(entries(t, env.store)) != 0 {
					t.Error("输入路径前取消仍写入了配置库")
				}
			})
		}
	}
}

func TestTUICancelFooterRespectsFocusAndWidth(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	source := filepath.Join(env.home, "original.yaml")
	put(t, source, config("https://footer.example.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Alpha", source)
	d, quit := startTestUI(t, testApp(env, locale.English))
	next := watchTUIFrames(d)
	d.resize(120, 24)
	requireTUIFrame(t, next, ">   Alpha", "Actions")
	d.press(tcell.KeyLeft, tcell.KeyDown, tcell.KeyEnter)
	requireTUIFrame(t, next, "Import source", "Esc Cancel")
	assertTUIBackdropFooterEmpty(t, d, "选择导入来源")
	d.press(tcell.KeyEscape)
	requireTUIFrame(t, next, "Cancelled.", "Enter Open", "Tab Catalog")

	// 不再输入按键：收起操作栏时，取消反馈不丢，提示跟随目录焦点及字格预算。
	d.resize(36, 24)
	requireTUIFrame(t, next, "Cancelled.", ">   Alpha", "Enter Details")
	frame, _ := d.snapshot()
	lines := strings.Split(frame, "\n")
	if footer := lines[len(lines)-1]; strings.Contains(footer, "Enter Open") || strings.ContainsRune(footer, '…') {
		t.Errorf("窄屏页脚保留了操作栏提示或截断了键位：%q", footer)
	}
	quit()
}
