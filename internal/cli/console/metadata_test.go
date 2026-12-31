package console

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestMetadataFormSuggestionsAndConfirmation(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
		var out bytes.Buffer
		in := bufio.NewReader(strings.NewReader("\n?east\n-\n?OPS\nops, 西区,ops\n?说明\ny\n"))
		c := Console{In: in, Out: &out, Lang: lang}
		m := model.Metadata{Name: "研发", Group: "old", Tags: []string{"old"}}
		values := interaction.Suggestions{Groups: []string{"East-Team", "West-Team"}, Tags: []string{"DevOps", "unused"}}
		if err := c.MetadataForm("cluster-a", &m, values); err != nil {
			t.Fatal(err)
		}
		if m.Name != "研发" || m.Group != "" || !slices.Equal(m.Tags, []string{"ops", "西区"}) || m.Description != "?说明" {
			t.Fatalf("元数据：%+v", m)
		}
		for _, want := range []string{lang.Text("Management info"), "cluster-a", "East-Team\n", "DevOps\n"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("缺少 %q：%q", want, out.String())
			}
		}
		if strings.Contains(out.String(), "West-Team") || strings.Contains(out.String(), "unused") {
			t.Fatalf("未过滤候选：%q", out.String())
		}
		if err := c.Confirm("Save?"); err != nil {
			t.Fatalf("表单预读了确认：%v", err)
		}
	}
}

func TestBatchFormProgressAndCancel(t *testing.T) {
	t.Setenv("TERM", "xterm")
	for _, terminal := range []bool{true, false} {
		var out bytes.Buffer
		c := Console{In: bufio.NewReader(strings.NewReader("/cancel\n")), Out: &out, Lang: i18n.English}
		if terminal {
			c.Out = tableOutput{&out, 60}
		}
		err := c.ImportForm("test", &model.Metadata{Name: "test"}, interaction.Suggestions{}, interaction.ImportProgress{Current: 2, Total: 3})
		if !errors.Is(err, interaction.ErrCancelled) || strings.Contains(out.String(), "Management info 2/3") != terminal || strings.Contains(out.String(), "entire import") != terminal {
			t.Fatalf("批量取消：%v %q", err, out.String())
		}
	}
}

func TestMetadataFormStopsAtFailedField(t *testing.T) {
	for _, input := range []string{"/cancel\n", "\n/cancel\n", "\n\n/cancel\n", "\n\n\n/cancel\n", "-\n"} {
		in := bufio.NewReader(strings.NewReader(input + "next\n"))
		c := Console{In: in, Out: io.Discard, Lang: i18n.English}
		err := c.MetadataForm("cluster", &model.Metadata{Name: "old"}, interaction.Suggestions{})
		if input == "-\n" {
			if err == nil || err.Error() != "name must not be empty" {
				t.Fatalf("清空名称：%v", err)
			}
		} else if !errors.Is(err, interaction.ErrCancelled) {
			t.Fatalf("input=%q err=%v", input, err)
		}
		if line, err := in.ReadString('\n'); err != nil || line != "next\n" {
			t.Fatalf("失败后仍读取输入：%q %v", line, err)
		}
	}
}

func TestMetadataFormEOFWhileSearchingEmptySuggestions(t *testing.T) {
	for input, prompt := range map[string]string{"\n?group\n": "Group [", "\n\n?tag\n": "Tags (comma-separated) ["} {
		var out bytes.Buffer
		c := Console{In: bufio.NewReader(strings.NewReader(input)), Out: &out, Lang: i18n.English}
		m := model.Metadata{Name: "old"}
		err := c.MetadataForm("cluster", &m, interaction.Suggestions{})
		if !errors.Is(err, interaction.ErrCancelled) || m.Group != "" || len(m.Tags) != 0 || strings.Count(out.String(), prompt) != 2 {
			t.Fatalf("空候选查询后 EOF 应取消当前字段：%+v %v %q", m, err, out.String())
		}
	}
}
