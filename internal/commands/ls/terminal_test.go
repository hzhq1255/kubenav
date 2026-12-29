package ls

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type catalogListTestTTY struct {
	fakeTTY
	width int
}

func (tty *catalogListTestTTY) TerminalWidth() int { return tty.width }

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
			writeCatalogListAt(tableOutput{Writer: &plain, width: width}, locale.English, "prod", rows, now)
			if width == 80 {
				var pipe bytes.Buffer
				writeCatalogListAt(&pipe, locale.English, "prod", rows, now)
				if pipe.String() != plain.String() {
					t.Errorf("非 TTY 无尺寸时应默认使用 80 列：\n%q", pipe.String())
				}
			}
			tty := &catalogListTestTTY{width: width}
			writeCatalogListAt(tty, locale.English, "prod", rows, now)
			styled := tty.String()
			for _, want := range []string{"\x1b[1m" + "NAME", "\x1b[1m" + "production", "\x1b[32m" + "available", "\x1b[31m" + "unavailable", "\x1b[2m" + "─"} {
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
			writeCatalogListAt(tty, locale.English, "prod", rows, now)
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
	writeCatalogList(out, locale.SimplifiedChinese, "", []environment.Item{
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
