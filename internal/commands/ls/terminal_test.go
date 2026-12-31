package ls

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type catalogListTestTTY struct {
	fakeTTY
	width int
}

func (tty *catalogListTestTTY) TerminalWidth() int { return tty.width }

func TestDistinctNameEndings(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	prefix := strings.Repeat("生产环境", 12)
	var rows []environment.Item
	for _, tail := range []string{"蓝区", "绿区", "primary", "secondary"} {
		rows = append(rows, environment.Item{Entry: model.Entry{Name: prefix + tail}, Server: "https://same.invalid"})
	}
	for _, width := range []int{60, 80, 120} {
		out := &catalogListTestTTY{width: width}
		writeCatalogList(out, i18n.English, "", rows)
		for _, tail := range []string{"蓝区", "绿区", "mary", "dary"} {
			if !strings.Contains(out.String(), tail) {
				t.Errorf("%d 缺少 %q: %s", width, tail, out.String())
			}
		}
	}
}

func TestCompactMetadataAndServer(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	out := &catalogListTestTTY{width: 80}
	writeCatalogList(out, i18n.English, "", []environment.Item{{Entry: model.Entry{Name: "prod", Group: "core", Tags: []string{"one"}}, Server: "https://api.invalid:6443"}})
	if !strings.Contains(out.String(), "Group: core  Tags: one  API Server: https://api.invalid:6443") {
		t.Fatal(out.String())
	}
}

func TestShortDuplicateNamesInReport(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	for _, n := range []int{2, 101} {
		rows := make([]environment.Item, n)
		for i := range rows {
			rows[i].Name = "prod"
		}
		for _, width := range []int{60, 80, 120} {
			out := &catalogListTestTTY{width: width}
			writeCatalogList(out, i18n.English, "", rows)
			for _, i := range []int{1, n} {
				if !strings.Contains(out.String(), fmt.Sprintf("prod #%d ", i)) {
					t.Errorf("%d 列缺少 prod #%d", width, i)
				}
			}
		}
	}
}

func TestReportNumberCollision(t *testing.T) {
	rows := make([]catalogListRow, 3)
	for i, name := range []string{"prod", "prod", "prod #1"} {
		rows[i].values[0] = name
	}
	if got := strings.Join(reportNames(rows, 20), ","); got != "prod #1,prod #2,prod #1 #3" {
		t.Fatal(got)
	}
}

func TestWideReportExpandsName(t *testing.T) {
	name := "production-华东-支付-system-long-cluster-name-001"
	out := &catalogListTestTTY{width: 209}
	writeCatalogList(out, i18n.English, "", []environment.Item{{Entry: model.Entry{Name: name}}})
	if !strings.Contains(out.String(), name) {
		t.Error(out.String())
	}
}

func TestCatalogListTTYKeepsPlainLayout(t *testing.T) {
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []environment.Item{
		{
			Entry:  model.Entry{ID: "prod", Name: "production", Probe: model.Probe{Time: now, Outcome: model.ProbePassed, Version: "v1.35.0"}},
			Server: "https://api.invalid:6443",
		},
		{Entry: model.Entry{Name: "staging", Probe: model.Probe{Time: now, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{Name: "unknown-review"}},
	}
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			allowTerminalColor(t)
			var plain bytes.Buffer
			writeCatalogListAt(tableOutput{Writer: &plain, width: width}, i18n.English, "prod", rows, now)
			if width == 80 {
				var pipe bytes.Buffer
				writeCatalogListAt(&pipe, i18n.English, "prod", rows, now)
				if "◆ KubeNav / "+pipe.String() != plain.String() {
					t.Errorf("非 TTY 无尺寸时应默认使用 80 列：\n%q", pipe.String())
				}
			}
			tty := &catalogListTestTTY{width: width}
			writeCatalogListAt(tty, i18n.English, "prod", rows, now)
			styled := tty.String()
			if !strings.Contains(styled, "◆ KubeNav") {
				t.Error("缺少统一标题")
			}
			for _, want := range []string{"\x1b[1m" + "NAME", "\x1b[1m" + "production", "\x1b[92m" + "available", "\x1b[91m" + "unavailable", "\x1b[95m─", "\x1b[94m─", "\x1b[96m─"} {
				if !strings.Contains(styled, want) {
					t.Errorf("缺少终端样式 %q：\n%q", want, styled)
				}
			}
			if !strings.Contains(styled, " unknown") {
				t.Errorf("未知状态不应着色：\n%q", styled)
			}
			if got := sgr.ReplaceAllString(styled, ""); got != plain.String() {
				t.Errorf("去掉 TTY 样式后应与非 TTY 一致：\n%s\n期望：\n%s", got, &plain)
			}
			t.Setenv("NO_COLOR", "")
			tty.Reset()
			writeCatalogListAt(tty, i18n.English, "prod", rows, now)
			if tty.String() != plain.String() || strings.Contains(plain.String(), "\x1b") {
				t.Errorf("非 TTY 或 NO_COLOR 输出不应带 ANSI 转义：\n%q", tty.String())
			}
		})
	}
}

func TestCatalogListDumbTerminalUsesASCIIDecoration(t *testing.T) {
	allowTerminalColor(t)
	t.Setenv("TERM", "dumb")
	out := &fakeTTY{}
	writeCatalogList(out, i18n.SimplifiedChinese, "", []environment.Item{
		{Entry: model.Entry{Name: "生产" + strings.Repeat("集群", 30)}},
	})
	got := out.String()
	if !strings.Contains(got, "\n  ---") || !strings.Contains(got, "生产") || !strings.Contains(got, "...") ||
		strings.ContainsAny(got, "\x1b─…") {
		t.Errorf("TERM=dumb 仅替换装饰并关闭颜色，不替换用户数据：\n%q", got)
	}
}

func TestClipCatalogListKeepsWholeGraphemes(t *testing.T) {
	if got := clipCatalogList("生产应用", 4, false); got != "生…" {
		t.Errorf("不应拆开宽字符：%q", got)
	}
	if got := clipCatalogList("e\u0301quipe", 2, false); got != "e\u0301…" {
		t.Errorf("不应拆开组合字符：%q", got)
	}
}
