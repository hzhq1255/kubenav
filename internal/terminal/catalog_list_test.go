package terminal

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestCatalogListAtTerminalWidths(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	const id = "0123456789abcdef0123456789abcdef"
	rows := []directory.Item{
		{
			Entry: catalog.Entry{
				ID: id, Name: "生产集群", Group: "华东e\u0301区域", Tags: []string{"支付", "核心"},
				Context: "hidden-context", Probe: catalog.Probe{Status: kube.Available, Version: "v1.35.0"},
			},
			Namespace: "payments", User: "hidden-operator",
			Server: "https://api.production." + strings.Repeat("very-long-region-", 5) + "example.invalid:6443",
		},
		{
			Entry:     catalog.Entry{Name: "staging"},
			Namespace: "team", Server: "https://staging.example.invalid",
		},
	}
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var out bytes.Buffer
			writeCatalogList(tableOutput{Writer: &out, width: width}, simplifiedChinese, id, rows)
			got := out.String()
			lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
			for _, line := range lines {
				if cellWidth(line) > width {
					t.Errorf("输出超过 %d 个终端字格：%q", width, line)
				}
			}
			for _, absent := range []string{id, "hidden-context", "hidden-operator", "┌", "│", "\x1b", rows[0].Server} {
				if strings.Contains(got, absent) {
					t.Errorf("列表不应包含 %q：\n%s", absent, got)
				}
			}
			for _, want := range []string{"* 生产集群", "可用 · v1.35.0", "华东e\u0301区域", "支付, 核心",
				"https://api.production.", "…", ":6443", "\n  staging", "未探测", "* 表示全局默认", "探测结果为历史记录"} {
				if !strings.Contains(got, want) {
					t.Errorf("列表缺少 %q：\n%s", want, got)
				}
			}
			column := func(line, value string) int {
				t.Helper()
				index := strings.Index(line, value)
				if index < 0 {
					t.Fatalf("%q 不在 %q 中", value, line)
				}
				return cellWidth(line[:index])
			}
			heading := lines[1]
			var prod, staging string
			for _, line := range lines {
				if strings.HasPrefix(line, "* 生产集群") {
					prod = line
				}
				if strings.HasPrefix(line, "  staging") {
					staging = line
				}
			}
			switch width {
			case 120:
				if !strings.Contains(heading, "API 地址") || !strings.Contains(heading, "标签") ||
					!strings.HasSuffix(staging, "—") || strings.Count(staging, "—") != 2 {
					t.Fatalf("宽版每条应为一行，混合列用占位符：\n%s", got)
				}
			case 80:
				if strings.Contains(heading, "API 地址") || !strings.Contains(got, "\n    API 地址：") {
					t.Fatalf("中版应将 API 地址作为缩进续行：\n%s", got)
				}
			case 60:
				if strings.Contains(heading, "命名空间") || !strings.Contains(got, "\n    命名空间：payments") {
					t.Fatalf("窄版命名空间应在续行：\n%s", got)
				}
			}
			if width >= 80 {
				if col := column(heading, "命名空间"); col != column(prod, "payments") || col != column(staging, "team") {
					t.Errorf("混合中英文时命名空间仍应左对齐：\n%s", got)
				}
			}
			if col := column(heading, "状态"); col != column(prod, "可用") || col != column(staging, "未探测") {
				t.Errorf("状态应左对齐：\n%s", got)
			}
		})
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
	rows := []directory.Item{
		{Entry: catalog.Entry{ID: "prod", Name: "production", Probe: catalog.Probe{Status: kube.Available, Version: "v1.35.0"}}},
		{Entry: catalog.Entry{Name: "staging", Probe: catalog.Probe{Status: kube.Timeout}}},
	}
	var plain bytes.Buffer
	writeCatalogList(&plain, english, "prod", rows)
	tty := &fakeTTY{}
	writeCatalogList(tty, english, "prod", rows)
	styled := tty.String()
	for _, want := range []string{sgrBold + "NAME", sgrBold + "production", sgrGreen + "available", sgrRed + "timeout", sgrDim + "─"} {
		if !strings.Contains(styled, want) {
			t.Errorf("缺少终端样式 %q：\n%q", want, styled)
		}
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(styled, ""); got != plain.String() {
		t.Errorf("去掉 TTY 样式后应与非 TTY 一致：\n%s\n期望：\n%s", got, &plain)
	}
	t.Setenv("NO_COLOR", "1")
	tty.Reset()
	writeCatalogList(tty, english, "prod", rows)
	if tty.String() != plain.String() || strings.Contains(plain.String(), "\x1b") {
		t.Errorf("非 TTY 或 NO_COLOR 输出不应带 ANSI 转义：\n%q", tty.String())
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
