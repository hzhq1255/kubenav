package selector

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/rivo/tview"
)

// 知识库里的代码块就是参考画面。只比较可见文字和相对位置，颜色由样式测试核对。
func TestSelectorVisualBaseline(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")
	doc, err := os.ReadFile("../../../docs/reference/modules/cli-selector/visual/selector.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := []environment.Item{
		{Entry: model.Entry{ID: "a", Name: "华东-01", Context: "east-admin", Group: "平台", Tags: []string{"网关", "预发布", "blue-green"}},
			Server: "https://east.example.invalid:6443", Namespace: "gateway", User: "deployer"},
		{Entry: model.Entry{ID: "b", Name: "华东-02", Context: "east-reader", Group: "研发", Tags: []string{"dev"}},
			Server: "https://east.example.invalid:6443", Namespace: "sandbox", User: "reader"},
		{Entry: model.Entry{ID: "c", Name: "west", Context: "west-admin"},
			Server: "https://west.example.invalid:6443", NamespaceImplicit: true, User: "admin"},
	}
	for _, width := range []int{60, 80, 120, 275} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			const height = 15
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(width, height)
			v := selectorView{Box: tview.NewBox(), lang: i18n.SimplifiedChinese, rows: rows, defaultID: "b",
				title: i18n.SimplifiedChinese.Text("Global default · Choose a context"), switching: true}
			v.SetRect(0, 0, width, height)
			v.filter("")
			v.Draw(screen)
			var lines []string
			for y := 0; y < height; y++ {
				lines = append(lines, strings.TrimRight(pickerText(screen, 0, y, width), " "))
			}
			block := fmt.Sprintf("### %d × %d\n\n```text\n%s\n```", width, height, strings.Join(lines, "\n"))
			if !strings.Contains(string(doc), block) {
				t.Errorf("选择器与 docs/reference/modules/cli-selector/visual/selector.md 不一致，请核对实际画面：\n%s", block)
			}
		})
	}
}
