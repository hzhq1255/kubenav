package selector

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func TestFilterReplacesEqualLengthResults(t *testing.T) {
	v := selectorView{lang: i18n.English, rows: []environment.Item{
		{Entry: model.Entry{Name: "prod-east"}}, {Entry: model.Entry{Name: "prod-west"}},
	}}
	for _, q := range []string{"east", "west", "east"} {
		v.filter(q)
		v.layout(106)
		if len(v.cells) != 1 || v.cells[0][0] != "prod-"+q {
			t.Fatalf("%s: %v", q, v.cells)
		}
	}
}

func TestLongNameSummaryKeepsNamespace(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(80, 18)
	v := selectorView{Box: tview.NewBox(), lang: i18n.SimplifiedChinese, rows: []environment.Item{{Entry: model.Entry{Name: strings.Repeat("生产环境", 10)}, Server: "https://api.invalid:6443", Namespace: "payments", User: "operator"}}}
	v.SetRect(0, 0, 80, 18)
	v.filter("")
	v.Draw(s)
	for y := 0; y < 18; y++ {
		line := pickerText(s, 0, y, 80)
		if strings.Contains(line, "api.invalid:6443") && strings.Contains(line, "payments") {
			return
		}
	}
	t.Fatal("长名称摘要缺少地址或命名空间")
}

func TestSimilarTargets(t *testing.T) {
	for _, width := range []int{106, 120} {
		v := selectorView{lang: i18n.English}
		for _, zone := range []string{"east", "west"} {
			v.rows = append(v.rows, environment.Item{Entry: model.Entry{Name: "生产支付系统多集群主环境区域部署-" + zone, Context: "shared-cluster-admin", Group: "payments", Tags: []string{"prod"}}, Server: "https://" + zone + ".invalid:6443", User: "operator", Namespace: "prod"})
		}
		v.filter("")
		v.layout(presentation.FrameWidth(width))
		for i, row := range v.cells {
			if row[0] != v.rows[i].Name || !strings.Contains(strings.Join(row, " "), v.rows[i].Server) {
				t.Errorf("%d: %v", width, row)
			}
		}
	}
}

func TestPickerLayoutsAndStyles(t *testing.T) {
	allowTerminalColor(t)
	rows := []environment.Item{
		{Entry: model.Entry{ID: "west", Name: "E\u0301" + strings.Repeat("环境", 20), Context: "原环境"},
			Server: "https://" + strings.Repeat("a", 80) + ".invalid:6443", User: "ref\nadmin", Namespace: "开发区"},
		{Entry: model.Entry{ID: "east", Name: "east[red]", Context: "东环境"}},
	}
	for locale, lang := range map[string]i18n.Language{"en": i18n.English, "zh-CN": i18n.SimplifiedChinese} {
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
				x := (width - presentation.FrameWidth(width)) / 2
				assertPickerText(t, screen, x, 2, "1–2 / 2")
				info := pickerText(screen, 0, 2, width)
				if !strings.Contains(info, lang.Text("Global default")+lang.Text(": ")+"east[red]") || strings.Contains(info, lang.Text("* = global default")) {
					t.Errorf("默认目标应保留原名且无重复图例：%s", info)
				}
				assertPickerText(t, screen, x+selectorNameX, 6, lang.Text("Name"))
				assertPickerText(t, screen, x+2, 7, ">")
				assertPickerText(t, screen, x+selectorNameX, 7, "E\u0301")
				assertPickerText(t, screen, x+selectorMarkerX, 8, "*")
				assertPickerText(t, screen, x+selectorNameX, 8, "east[red]")
				header := pickerText(screen, 0, 6, width)
				if strings.Contains(header, lang.Text("Context")) != (width >= presentation.Narrow) ||
					strings.Contains(header, lang.Text("API Server")) != (width >= selectorAPIWidth) ||
					strings.Contains(header, lang.Text("Tags")) {
					t.Errorf("候选列不符合断点或空列规则: %q", header)
				}
				row := pickerText(screen, 0, 7, width)
				if !strings.Contains(row, "…") || strings.Contains(row, "│") ||
					width >= presentation.Wide && (!strings.Contains(row, "https://") || !strings.Contains(row, ":6443")) {
					t.Errorf("按字格中截地址或尾截名称，不画格线: %q", row)
				}
				assertFocus := func(want tcell.Color) {
					t.Helper()
					background := tcell.ColorDefault
					if want != tcell.ColorDefault {
						background = tcell.GetColor(presentation.RowBackground)
					}
					_, _, style, _ := screen.GetContent(x+2, 7)
					if fg, bg, attr := style.Decompose(); fg != want || bg != background || attr != tcell.AttrBold {
						t.Errorf("焦点样式得到 %v，期望 %v", style, want)
					}
					_, _, style, _ = screen.GetContent(x+selectorNameX, 7)
					if style.Underline(false) != tcell.StyleDefault.Foreground(want).Background(background).Bold(true) || style == style.Underline(false) {
						t.Errorf("焦点名称应使用焦点色、加粗和下划线: %v", style)
					}
				}
				assertFocus(tcell.GetColor(presentation.RowText))
				for _, noColor := range []string{"", "1"} {
					t.Setenv("NO_COLOR", noColor)
					screen.Clear()
					view.Draw(screen)
					assertFocus(tcell.ColorDefault)
					if got := pickerText(screen, 0, 7, width); got != row {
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
			v := selectorView{Box: tview.NewBox(), lang: i18n.SimplifiedChinese, rows: rows, defaultID: "1"}
			v.SetRect(0, 0, width, 20)
			v.filter("")
			v.Draw(screen)
			x := (width - presentation.FrameWidth(width)) / 2
			row := pickerText(screen, 0, 7, width)
			hint := pickerText(screen, 0, 16, width)
			if !strings.Contains(hint, v.lang.Text("Tab Full details")) ||
				!strings.Contains(hint, "◇ 环境0  /  研发") {
				t.Errorf("焦点摘要与详情入口应始终可见: %q", hint)
			}
			if width == 275 && (!strings.Contains(row, tags) || render.Width(strings.TrimRight(row, " ")) > width-x) {
				t.Errorf("短列不应挤占标签空间或横跨全屏: %q", row)
			}
			t.Setenv("NO_COLOR", "1")
			v.current = 1
			screen.Clear()
			v.Draw(screen)
			assertPickerText(t, screen, x+2, 8, "> *")
			if got := pickerText(screen, 0, 7, width); got != strings.Replace(row, "▌>", "  ", 1) {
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
			v := selectorView{Box: tview.NewBox(), lang: i18n.SimplifiedChinese, rows: rows, defaultID: "c"}
			v.SetRect(0, 0, width, 18)
			v.filter("")
			v.Draw(screen)
			for i, suffix := range []string{"甲", "乙"} {
				if row := pickerText(screen, selectorNameX, 7+i, width-selectorNameX); !strings.Contains(row, suffix) {
					t.Errorf("截断碰撞没有保留差异后缀: %q", row)
				}
			}
			if row := pickerText(screen, 0, 9, width); !strings.Contains(row, "配置无效") || strings.Contains(row, "底层诊断") {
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
	for _, want := range []string{"Name: " + name, "API Server: " + server, "Context: prod-ctx", "User: ops", "Namespace: default"} {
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
	if !strings.Contains(frames[0], "Tab Full details") || !strings.Contains(frames[0], ":6443") ||
		!strings.Contains(frames[1], "API Server:") || !strings.Contains(frames[1], "https://") || strings.Contains(frames[1], "…") {
		t.Errorf("摘要应提示完整详情，详情应折行而不是省略：\n%s\n%s", frames[0], frames[1])
	}
	for _, want := range []string{".example.invalid:6443", "Context: prod-ctx", "Namespace: default", "User: operator"} {
		if !strings.Contains(frames[2], want) {
			t.Errorf("滚动到底后缺少完整字段 %q\n%s", want, frames[2])
		}
	}
}
