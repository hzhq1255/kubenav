package terminal

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestCatalogListAtTerminalWidths(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	const id = "0123456789abcdef0123456789abcdef"
	rows := []directory.Item{
		{
			Entry: catalog.Entry{
				ID: id, Name: "生产集群", Group: "华东e\u0301区域", Tags: []string{"支付", "核心"},
				Context: "hidden-context", Description: "hidden-description",
				Probe: catalog.Probe{Time: now.Add(-time.Hour), Outcome: catalog.ProbePassed, Status: kube.Available, Version: "v1.35.0"},
			},
			Namespace: "hidden-namespace", User: "hidden-operator", Server: "https://hidden-server.invalid:6443",
		},
		{
			Entry: catalog.Entry{Name: "staging", Probe: catalog.Probe{
				Time: now.Add(-25 * time.Hour), Outcome: catalog.ProbePassed, Status: kube.Available,
			}},
		},
		{
			Entry: catalog.Entry{Name: "rejected", Probe: catalog.Probe{
				Time: now.Add(-time.Hour), Outcome: catalog.ProbeFailed, Status: kube.Available,
			}},
		},
	}
	for _, tt := range []struct {
		name                            string
		lang                            language
		availability, group, tags       string
		groupLabel, tagsLabel           string
		available, unavailable, unknown string
		legend, window, hint            string
	}{
		{"zh-CN", simplifiedChinese, "可用性", "分组", "标签", "分组：", "标签：", "可用", "不可用", "未知",
			"* 表示全局默认", "过去 24 小时内的探测结果", "运行 kubenav probe 名称或ID 查看详情。"},
		{"en", english, "AVAILABILITY", "GROUP", "TAGS", "Group: ", "Tags: ", "available", "unavailable", "unknown",
			"* = global default", "probes from the past 24 hours", "Run kubenav probe NAME|ID for details."},
	} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogListAt(tableOutput{Writer: &out, width: width}, tt.lang, id, rows, now)
				got := out.String()
				lines := strings.Split(got, "\n")
				for _, line := range lines {
					if cellWidth(line) > width || strings.HasSuffix(line, " ") {
						t.Errorf("输出超过 %d 个终端字格或含行尾空格：%q", width, line)
					}
				}
				for _, absent := range []string{id, "hidden-", ":6443", "v1.35.0", "API SERVER", "API 地址",
					"NAMESPACE", "命名空间", "未探测", "not probed", "┌", "│", "\x1b"} {
					if strings.Contains(got, absent) {
						t.Errorf("列表不应包含 %q：\n%s", absent, got)
					}
				}
				for _, want := range []string{tt.legend, tt.window, tt.hint, "华东e\u0301区域", "支付, 核心"} {
					if !strings.Contains(got, want) {
						t.Errorf("列表缺少 %q：\n%s", want, got)
					}
				}
				if len(lines) < 6 {
					t.Fatalf("缺少标题或条目：\n%s", got)
				}
				column := func(line, value string) int {
					t.Helper()
					index := strings.Index(line, value)
					if index < 0 {
						t.Fatalf("%q 不在 %q 中\n%s", value, line, got)
					}
					return cellWidth(line[:index])
				}
				heading, prod, staging, rejected := lines[1], lines[3], lines[4], lines[5]
				if width < 120 {
					if !strings.HasPrefix(lines[4], "    "+tt.groupLabel+"华东e\u0301区域") ||
						!strings.Contains(lines[4], tt.tagsLabel+"支付, 核心") ||
						strings.Contains(heading, tt.group) || strings.Contains(heading, tt.tags) ||
						strings.Count(got, "\n    ") != 1 {
						t.Fatalf("中窄版仅为非空分组和标签增加缩进续行：\n%s", got)
					}
					staging, rejected = lines[5], lines[6]
				} else {
					if column(heading, tt.group) != column(prod, "华东e\u0301区域") ||
						column(heading, tt.tags) != column(prod, "支付, 核心") ||
						!strings.HasSuffix(staging, "—") || strings.Count(staging, "—") != 2 ||
						strings.Contains(got, "\n    ") {
						t.Fatalf("宽版每条应为一行，分组标签左对齐，缺值时占位：\n%s", got)
					}
				}
				if !strings.HasPrefix(prod, "* 生产集群") || !strings.HasPrefix(staging, "  staging") ||
					!strings.HasPrefix(rejected, "  rejected") {
					t.Fatalf("仅全局默认条目应带标记：\n%s", got)
				}
				if col := column(heading, tt.availability); col != column(prod, tt.available) ||
					col != column(staging, tt.unknown) || col != column(rejected, tt.unavailable) {
					t.Errorf("可用性应左对齐：\n%s", got)
				}
			})
		}
	}
}

func TestCatalogListClipsLongValues(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	row := directory.Item{Entry: catalog.Entry{
		Name: "生产e\u0301" + strings.Repeat("集群", 40), Group: "华东" + strings.Repeat("区域", 40),
		Tags: []string{"支付" + strings.Repeat("核心", 40)},
	}}
	for _, tt := range []struct {
		name string
		lang language
	}{{"zh-CN", simplifiedChinese}, {"en", english}} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogList(tableOutput{Writer: &out, width: width}, tt.lang, "", []directory.Item{row})
				got := out.String()
				for _, line := range strings.Split(got, "\n") {
					if cellWidth(line) > width {
						t.Errorf("裁剪后仍超过 %d 个终端字格：%q", width, line)
					}
				}
				if strings.Count(got, "…") != 3 || !strings.Contains(got, "生产e\u0301") ||
					!strings.Contains(got, "华东") || !strings.Contains(got, "支付") {
					t.Errorf("长名称、分组和标签应保留开头并各自尾截：\n%s", got)
				}
			})
		}
	}
}

func TestCatalogListHidesUnusedMetadataColumns(t *testing.T) {
	for _, tt := range []struct {
		name, group string
		tags        []string
	}{
		{name: "empty"},
		{name: "group", group: "platform"},
		{name: "tags", tags: []string{"west"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			row := directory.Item{Entry: catalog.Entry{Name: "prod", Group: tt.group, Tags: tt.tags}}
			var out bytes.Buffer
			writeCatalogList(tableOutput{Writer: &out, width: 120}, english, "", []directory.Item{row})
			header := strings.Split(out.String(), "\n")[1]
			if strings.Contains(header, "GROUP") != (tt.group != "") || strings.Contains(header, "TAGS") != (len(tt.tags) > 0) {
				t.Fatalf("应仅隐藏完全没有值的可选列：\n%s", &out)
			}
		})
	}
}

func TestCatalogListTTYKeepsPlainLayout(t *testing.T) {
	allowTerminalColor(t)
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []directory.Item{
		{Entry: catalog.Entry{ID: "prod", Name: "production", Probe: catalog.Probe{Time: now, Outcome: catalog.ProbePassed}}},
		{Entry: catalog.Entry{Name: "staging", Probe: catalog.Probe{Time: now, Outcome: catalog.ProbeFailed}}},
		{Entry: catalog.Entry{Name: "unknown-review"}},
	}
	var plain bytes.Buffer
	writeCatalogListAt(&plain, english, "prod", rows, now)
	tty := &fakeTTY{}
	writeCatalogListAt(tty, english, "prod", rows, now)
	styled := tty.String()
	for _, want := range []string{sgrBold + "NAME", sgrBold + "production", sgrGreen + "available", sgrRed + "unavailable", sgrDim + "─"} {
		if !strings.Contains(styled, want) {
			t.Errorf("缺少终端样式 %q：\n%q", want, styled)
		}
	}
	if !strings.Contains(styled, " unknown\n") {
		t.Errorf("未知状态不应着色：\n%q", styled)
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(styled, ""); got != plain.String() {
		t.Errorf("去掉 TTY 样式后应与非 TTY 一致：\n%s\n期望：\n%s", got, &plain)
	}
	t.Setenv("NO_COLOR", "")
	tty.Reset()
	writeCatalogListAt(tty, english, "prod", rows, now)
	if tty.String() != plain.String() || strings.Contains(plain.String(), "\x1b") {
		t.Errorf("非 TTY 或 NO_COLOR 输出不应带 ANSI 转义：\n%q", tty.String())
	}
}

func TestCatalogListDumbTerminalUsesASCIIDecoration(t *testing.T) {
	allowTerminalColor(t)
	t.Setenv("TERM", "dumb")
	out := &fakeTTY{}
	writeCatalogList(out, simplifiedChinese, "", []directory.Item{
		{Entry: catalog.Entry{Name: "生产" + strings.Repeat("集群", 30)}},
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
