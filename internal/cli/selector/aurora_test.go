package selector

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
)

func TestAuroraFocusAndSearch(t *testing.T) {
	allowTerminalColor(t)
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(80, 15)
	v := selectorView{Box: tview.NewBox(), search: tview.NewInputField().SetText("东"), defaultID: "a",
		rows: []environment.Item{{Entry: model.Entry{ID: "a", Name: "华东[red]"}}, {Entry: model.Entry{ID: "b", Name: "东区"}}}}
	v.SetRect(0, 0, 80, 15)
	v.filter("东")
	cell := func(x, y int) tcell.Style { _, _, st, _ := s.GetContent(x, y); return st }
	v.Draw(s)
	assertPickerText(t, s, 1, 7, "▌> *  华东[red]")
	if st := cell(9, 8); st != st.Underline(false) {
		t.Error("命中后的非焦点文本残留下划线")
	}
	fg, bg, _ := cell(9, 7).Decompose()
	if other, _, _ := cell(7, 7).Decompose(); fg == other || bg == tcell.ColorDefault {
		t.Fatal("命中与焦点应同时可辨")
	}
	for _, x := range []int{0, 3, 6, 20, 79} {
		if _, got, _ := cell(x, 7).Decompose(); got != bg {
			t.Errorf("第 %d 列背景断开", x)
		}
	}
	v.move(1)
	s.Clear()
	v.Draw(s)
	if _, old, _ := cell(79, 7).Decompose(); old != tcell.ColorDefault {
		t.Error("旧行残留")
	}
	if _, got, _ := cell(79, 8).Decompose(); got != bg {
		t.Error("焦点未移动")
	}
}

func TestAuroraWideFrame(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(273, 56)
	v := selectorView{Box: tview.NewBox(), rows: []environment.Item{
		{Entry: model.Entry{ID: "1", Name: "Alpha", Probe: model.Probe{Status: "available"}}, Namespace: "edge", Server: "https://a.invalid/private"},
		{Entry: model.Entry{ID: "2", Name: "Beta", Probe: model.Probe{Status: "available"}}, ViewedDigest: "changed", Namespace: "apps", Server: "https://b.invalid"},
	}}
	v.SetRect(0, 0, 273, 56)
	v.filter("")
	for i, want := range []string{"◇ Alpha  /  edge", "◇ Beta  /  apps"} {
		v.move(i)
		s.Clear()
		v.Draw(s)
		const top = 12
		assertPickerText(t, s, 13, top, "◆ KubeNav")
		assertPickerText(t, s, 13, top+1, strings.Repeat("─", 247))
		assertPickerText(t, s, 13, top+3, "╭─")
		assertPickerText(t, s, 13, top+4, "│ / ")
		assertPickerText(t, s, 259, top+5, "╯")
		assertPickerText(t, s, 13, top+14, want)
		if strings.Contains(pickerText(s, 0, top+15, 273), "Last service check: available") != (i == 0) {
			t.Error("仅显示与当前文件一致的服务历史")
		}
		if strings.Contains(pickerText(s, 0, top+15, 273), "/private") {
			t.Fatal("摘要泄漏路径")
		}
	}
	v.togglePanel(selectorDetails)
	s.Clear()
	v.Draw(s)
	title, footer := -1, -1
	for y := range 56 {
		row := pickerText(s, 0, y, 273)
		if strings.Contains(row, "◆ KubeNav") && strings.Contains(row, "Selected context") {
			title = y
		}
		if strings.Contains(row, "Tab Back") {
			footer = y
		}
	}
	if title < 1 || footer <= title || footer-title > 13 {
		t.Errorf("详情高度没有随内容收拢：%d..%d", title, footer)
	}
}

func TestAuroraNumberNeverMatches(t *testing.T) {
	allowTerminalColor(t)
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(36, 12)
	// 原名与合成的「… #1」恰好相同，仍只能高亮可见原文。
	name := strings.Repeat("a", 25) + "… #1-long"
	v := selectorView{Box: tview.NewBox(), search: tview.NewInputField().SetText("#1"),
		rows: []environment.Item{{Entry: model.Entry{ID: "a", Name: name}}, {Entry: model.Entry{ID: "b", Name: name}}}}
	v.SetRect(0, 0, 36, 12)
	v.filter("#1")
	v.Draw(s)
	assertPickerText(t, s, 32, 4, "… #1")
	_, _, style, _ := s.GetContent(34, 4)
	if fg, _, _ := style.Decompose(); fg != tcell.GetColor(presentation.RowText) {
		t.Errorf("编号被误标: %v", style)
	}
}
