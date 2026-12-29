package selector

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func TestPickerLayoutsAndStyles(t *testing.T) {
	allowTerminalColor(t)
	rows := []environment.Item{
		{Entry: model.Entry{ID: "west", Name: "E\u0301" + strings.Repeat("环境", 20), Context: "原环境"},
			Server: "https://" + strings.Repeat("a", 80) + ".invalid:6443", User: "ref\nadmin", Namespace: "开发区"},
		{Entry: model.Entry{ID: "east", Name: "east[red]", Context: "东环境"}},
	}
	for locale, lang := range map[string]locale.Language{"en": locale.English, "zh-CN": locale.SimplifiedChinese} {
		for _, width := range []int{60, 71, 72, 80, 111, 112, 120} {
			t.Run(fmt.Sprintf("%s/%d", locale, width), func(t *testing.T) {
				screen := tcell.NewSimulationScreen("UTF-8")
				if err := screen.Init(); err != nil {
					t.Fatal(err)
				}
				defer screen.Fini()
				screen.SetSize(width, 18)
				view := selectorView{Box: tview.NewBox(), lang: lang, rows: rows, defaultID: "east"}
				view.SetRect(0, 0, width, 18)
				view.filter("")
				view.Draw(screen)
				assertPickerText(t, screen, 0, 1, "1–2 / 2  "+lang.Text("* = global default"))
				assertPickerText(t, screen, selectorNameX, 2, lang.Text("Name"))
				assertPickerText(t, screen, 2, 3, ">")
				assertPickerText(t, screen, selectorNameX, 3, "E\u0301")
				assertPickerText(t, screen, selectorMarkerX, 4, "*")
				assertPickerText(t, screen, selectorNameX, 4, "east[red]")
				header := pickerText(screen, 0, 2, width)
				if strings.Contains(header, lang.Text("Context")) != (width >= presentation.Narrow) ||
					strings.Contains(header, lang.Text("API Server")) != (width >= presentation.Wide) ||
					strings.Contains(header, lang.Text("Tags")) {
					t.Errorf("候选列不符合断点或空列规则: %q", header)
				}
				row := pickerText(screen, 0, 3, width)
				if !strings.Contains(row, "…") || strings.Contains(row, "│") ||
					width >= presentation.Wide && (!strings.Contains(row, "https://") || !strings.Contains(row, ":6443")) {
					t.Errorf("按字格中截地址或尾截名称，不画格线: %q", row)
				}
				assertFocus := func(want tcell.Color) {
					t.Helper()
					_, _, style, _ := screen.GetContent(2, 3)
					if fg, bg, attr := style.Decompose(); fg != want || bg != tcell.ColorDefault || attr != tcell.AttrBold {
						t.Errorf("焦点样式得到 %v，期望 %v", style, want)
					}
					_, _, style, _ = screen.GetContent(selectorNameX, 3)
					if style.Underline(false) != tcell.StyleDefault.Foreground(want).Bold(true) || style == style.Underline(false) {
						t.Errorf("焦点名称应使用焦点色、加粗和下划线: %v", style)
					}
				}
				assertFocus(tcell.ColorAqua)
				for _, noColor := range []string{"", "1"} {
					t.Setenv("NO_COLOR", noColor)
					screen.Clear()
					view.Draw(screen)
					assertFocus(tcell.ColorDefault)
					if got := pickerText(screen, 0, 3, width); got != row {
						t.Errorf("色彩能力不应影响文字布局: %q / %q", row, got)
					}
				}
			})
		}
	}
}

func TestPickerFitsShortColumnsAndLongTags(t *testing.T) {
	allowTerminalColor(t)
	const tags = "研发平台, 华东生产环境, release-candidate"
	rows := make([]environment.Item, 10)
	for i := range rows {
		rows[i] = environment.Item{
			Entry: model.Entry{ID: fmt.Sprint(i), Name: fmt.Sprintf("环境%d", i), Context: "开发",
				Group: "平台", Tags: strings.Split(tags, ", ")},
			Server: "https://dev.invalid:6443", Namespace: "研发", User: "ops",
		}
	}
	for _, width := range []int{60, 80, 120, 275} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, 20)
			v := selectorView{Box: tview.NewBox(), lang: locale.SimplifiedChinese, rows: rows, defaultID: "1"}
			v.SetRect(0, 0, width, 20)
			v.filter("")
			v.Draw(screen)
			row := pickerText(screen, 0, 3, width)
			hint := pickerText(screen, 0, 13, width)
			if !strings.Contains(hint, v.lang.Text("Tab Full details")) ||
				strings.Contains(hint, v.lang.Text("Selected context")) != (width < presentation.Wide) {
				t.Errorf("仅在有补充字段时显示摘要标题: %q", hint)
			}
			if width == 275 && (!strings.Contains(row, tags) || render.Width(strings.TrimRight(row, " ")) > 140) {
				t.Errorf("短列不应挤占标签空间或横跨全屏: %q", row)
			}
			t.Setenv("NO_COLOR", "1")
			v.current = 1
			screen.Clear()
			v.Draw(screen)
			assertPickerText(t, screen, 2, 4, "> *")
			if got := pickerText(screen, 0, 3, width); got != strings.Replace(row, ">", " ", 1) {
				t.Errorf("移动焦点及去色后列布局改变: %q / %q", got, row)
			}
		})
	}
}

func TestPickerDistinguishesClippedRowsAndKeepsInvalidStatus(t *testing.T) {
	prefix := strings.Repeat("环境", 24)
	server := "https://" + strings.Repeat("a", 40)
	tail := strings.Repeat("b", 20) + ".invalid:6443"
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: prefix + "甲", Context: "shared"}, Server: server + "a" + tail, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "b", Name: prefix + "乙", Context: "shared"}, Server: server + "b" + tail, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "c", Name: "已损坏"}, ConfigProblem: errors.New("不应显示的底层诊断")},
	}
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, 18)
			v := selectorView{Box: tview.NewBox(), lang: locale.SimplifiedChinese, rows: rows, defaultID: "c"}
			v.SetRect(0, 0, width, 18)
			v.filter("")
			v.Draw(screen)
			for i, suffix := range []string{"… #1", "… #2"} {
				if row := pickerText(screen, selectorNameX, 3+i, width-selectorNameX); !strings.Contains(row, suffix) {
					t.Errorf("截断碰撞没有可见的稳定编号: %q", row)
				}
			}
			if row := pickerText(screen, 0, 5, width); !strings.Contains(row, "配置无效") || strings.Contains(row, "底层诊断") {
				t.Errorf("应显示短状态而不是原始诊断: %q", row)
			}
		})
	}
}

func TestWidePickerShowsFullValuesBeforeSelection(t *testing.T) {
	name := strings.Repeat("long-name-", 8) + "target"
	server := "https://" + strings.Repeat("a", 70) + ".example.invalid:6443"
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: name, Context: "prod-ctx"}, Server: server, User: "ops", NamespaceImplicit: true},
		{Entry: model.Entry{ID: "b", Name: "other"}},
	}
	var frames []string
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 120, height: 18,
		events:  []tcell.Event{pickerKey(tcell.KeyTab), pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyTab), pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter)},
		capture: func(frame string) { frames = append(frames, frame) },
	}
	got, err := runPicker(t, rows, screen)
	if err != nil || got.ID != "b" || len(frames) < 5 {
		t.Fatalf("详情中的 Enter 不应确认；返回后可选其他项: ID=%q, err=%v, %d 帧", got.ID, err, len(frames))
	}
	for _, want := range []string{"Tab Full details", "Name: " + name, "API Server: " + server} {
		if !strings.Contains(frames[0], want) {
			t.Errorf("宽屏摘要未显示 %q", want)
		}
	}
	for _, want := range []string{"Name: " + name, "API Server: " + server, "Context: prod-ctx", "User: ops", "Namespace: default (implicit)"} {
		if !strings.Contains(frames[1], want) {
			t.Errorf("确认前的完整详情缺少 %q", want)
		}
	}
}

func TestNarrowPickerScrollsDetailsWithoutClipping(t *testing.T) {
	server := "https://" + strings.Repeat("a", 260) + ".example.invalid:6443"
	rows := []environment.Item{{
		Entry:  model.Entry{ID: "a", Name: strings.Repeat("环境", 80), Context: "prod-ctx"},
		Server: server, User: "operator", NamespaceImplicit: true,
	}}
	var frames []string
	screen := &pickerScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), width: 60, height: 12,
		events:  []tcell.Event{pickerKey(tcell.KeyTab), pickerKey(tcell.KeyEnd), pickerKey(tcell.KeyEscape)},
		capture: func(frame string) { frames = append(frames, frame) },
	}
	if _, err := runPicker(t, rows, screen); !errors.Is(err, interaction.ErrCancelled) || len(frames) < 3 {
		t.Fatalf("详情内应能滚动、取消: %v, %d 帧", err, len(frames))
	}
	if !strings.Contains(frames[0], "Tab Full details") ||
		!strings.Contains(frames[1], "API Server:") || !strings.Contains(frames[1], "https://") || strings.Contains(frames[1], "…") {
		t.Errorf("摘要应提示完整详情，详情应折行而不是省略：\n%s\n%s", frames[0], frames[1])
	}
	for _, want := range []string{".example.invalid:6443", "Context: prod-ctx", "Namespace: default (implicit)", "User: operator"} {
		if !strings.Contains(frames[2], want) {
			t.Errorf("滚动到底后缺少完整字段 %q\n%s", want, frames[2])
		}
	}
}
