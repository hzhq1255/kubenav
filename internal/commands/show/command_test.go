package show

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/hzhq1255/kubenav/testdata/clitest"
)

type detailDirectory struct{ unreadableDirectory }

func TestShowCancellationSkipsPrinter(t *testing.T) {
	var out bytes.Buffer
	o := output.New(&out, nil, i18n.English).WithMachinePrinter(func(io.Writer, any, protocol.Format) error {
		t.Fatal("取消选择不应调用机器 Printer")
		return nil
	})
	cmd := New(Options{Output: o, Choose: func(string) (environment.Item, error) { return environment.Item{}, interaction.ErrCancelled }})
	cmd.SetArgs([]string{"dev"})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.Execute(); err != interaction.ErrCancelled || out.Len() != 0 {
		t.Fatalf("err=%v output=%q", err, out.String())
	}
}

func (detailDirectory) ConfigPath(id string) string { return "/managed/" + id }
func (detailDirectory) DefaultID() string           { return "selected" }

func TestShowTerminalSections(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm")
	for _, width := range []int{60, 80, 120} {
		for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
			out := &clitest.Screen{Width: width}
			dir := &detailDirectory{}
			cmd := New(Options{
				Directory: dir, Defaults: dir, Output: output.New(out, nil, lang),
				Choose: func(string) (environment.Item, error) {
					return environment.Item{Entry: model.Entry{ID: "selected", Name: "研发"}}, nil
				},
			})
			cmd.SetArgs([]string{"dev"})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			for _, section := range interaction.EntrySections() {
				if !strings.Contains(out.String(), lang.Text(section)) {
					t.Errorf("%d 列缺少 %s：%s", width, section, out.String())
				}
			}
		}
	}
}

func TestShowRendersChosenEntry(t *testing.T) {
	var out bytes.Buffer
	dir := &detailDirectory{}
	cmd := New(Options{
		Directory: dir, Defaults: dir, Output: output.New(&out, nil, i18n.English),
		Choose: func(query string) (environment.Item, error) {
			if query != "dev" {
				t.Fatalf("query=%q", query)
			}
			return environment.Item{Entry: model.Entry{ID: "selected", Name: "dev-team"}}, nil
		},
	})
	cmd.SetArgs([]string{"dev"})
	if err := cmd.Execute(); err != nil || !strings.HasPrefix(out.String(), "dev-team\n") ||
		!strings.Contains(out.String(), "Config file: /managed/selected") {
		t.Fatalf("详情=%q err=%v", out.String(), err)
	}
}

type unreadableDirectory struct {
	id  string
	err error
}

func (d *unreadableDirectory) Item(id string) (environment.Item, error) {
	d.id = id
	return environment.Item{}, d.err
}

func (*unreadableDirectory) ConfigPath(string) string { panic("读取失败后不应查询路径") }

func TestMachineShowStopsAtItemReadFailure(t *testing.T) {
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			dir := &unreadableDirectory{err: errors.New("read failed")}
			cmd := New(Options{
				Directory: dir, Output: output.New(&out, nil, i18n.English),
				Exact: func(string) (string, error) { return "resolved-id", nil },
				Choose: func(string) (environment.Item, error) {
					t.Fatal("机器输出不能回退到交互选择")
					return environment.Item{}, nil
				},
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs([]string{"demo", "-o", format})
			if err := cmd.Execute(); err != dir.err || dir.id != "resolved-id" || out.Len() != 0 {
				t.Fatalf("id=%q err=%v output=%q", dir.id, err, out.String())
			}
		})
	}
}

func TestMachineShowStopsAtExactLookup(t *testing.T) {
	ambiguous := errors.New("ambiguous")
	cmd := New(Options{Exact: func(query string) (string, error) {
		if query != "two words" {
			t.Fatalf("目标被改写: %q", query)
		}
		return "", ambiguous
	}})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"two words", "--output", "yaml"})
	if err := cmd.Execute(); err != ambiguous {
		t.Fatalf("未保留精确查找错误: %v", err)
	}
}
