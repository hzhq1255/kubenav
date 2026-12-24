package terminal

import (
	"bytes"
	"errors"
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
	const (
		id        = "0123456789abcdef0123456789abcdef"
		namespace = "业务空间"
		group     = "华东e\u0301区"
		tags      = "支付, 核心"
		version   = "v1.35.0"
		origin    = "https://api.invalid:6443"
	)
	rows := []directory.Item{
		{
			Entry: catalog.Entry{
				ID: id, Name: "生产集群", Group: group, Tags: []string{"支付", "核心"},
				Context: "hidden-context", Description: "hidden-description",
				Probe: catalog.Probe{Time: now.Add(-time.Hour), Outcome: catalog.ProbePassed, Status: kube.Available, Version: version},
			},
			Namespace: namespace, User: "hidden-operator",
			Server: "https://hidden-user:hidden-password@api.invalid:6443/hidden-path?token=hidden-query#hidden-fragment",
		},
		{
			Entry: catalog.Entry{Name: "staging", Probe: catalog.Probe{
				Time: now.Add(-24 * time.Hour), Outcome: catalog.ProbePassed, Status: kube.Available, Version: "v1.34.0",
			}},
			Namespace: "default", NamespaceImplicit: true,
		},
		{
			Entry: catalog.Entry{Name: "rejected", Probe: catalog.Probe{
				Time: now.Add(-time.Hour), Outcome: catalog.ProbePassed, Status: kube.Available,
			}},
			ConfigProblem: errors.New("hidden-config-error"),
			Server:        "ssh://hidden-unsupported.invalid/hidden-path",
		},
	}
	for _, tt := range []struct {
		name                            string
		lang                            language
		header, detailLabels            []string
		implicit                        string
		available, unavailable, unknown string
		legend, window, hint            string
	}{
		{"zh-CN", simplifiedChinese,
			[]string{"名称", "命名空间", "可用性", "分组", "标签", "Kubernetes 版本", "API 地址"},
			[]string{"命名空间：", "分组：", "标签：", "Kubernetes 版本：", "API 地址："},
			"default（隐式）", "可用", "不可用", "未知",
			"* 表示全局默认", "过去 24 小时内的探测结果", "运行 kubenav probe 名称或ID 查看详情。"},
		{"en", english,
			[]string{"NAME", "NAMESPACE", "AVAILABILITY", "GROUP", "TAGS", "KUBERNETES VERSION", "API SERVER"},
			[]string{"Namespace: ", "Group: ", "Tags: ", "Kubernetes version: ", "API Server: "},
			"default (implicit)", "available", "unavailable", "unknown",
			"* = global default", "probes from the past 24 hours", "Run kubenav probe NAME|ID for details."},
	} {
		for _, width := range []int{60, 80, 112, 120} {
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
				for _, absent := range []string{id, "hidden-", "ssh://", "未探测", "not probed", "┌", "│", "\x1b"} {
					if strings.Contains(got, absent) {
						t.Errorf("列表不应包含 %q：\n%s", absent, got)
					}
				}
				for _, want := range []string{tt.legend, tt.window, tt.hint, "v1.34.0"} {
					if !strings.Contains(got, want) {
						t.Errorf("列表缺少 %q：\n%s", want, got)
					}
				}
				column := func(line, value string) int {
					t.Helper()
					index := strings.Index(line, value)
					if index < 0 {
						t.Fatalf("%q 不在 %q 中\n%s", value, line, got)
					}
					return cellWidth(line[:index])
				}
				entry := func(prefix string) (string, []string) {
					t.Helper()
					for i, line := range lines {
						if strings.HasPrefix(line, prefix) {
							end := i + 1
							for end < len(lines) && strings.HasPrefix(lines[end], "    ") {
								end++
							}
							return line, lines[i+1 : end]
						}
					}
					t.Fatalf("缺少条目 %q：\n%s", prefix, got)
					return "", nil
				}
				heading := lines[1]
				prod, prodDetails := entry("* 生产集群")
				staging, stagingDetails := entry("  staging")
				rejected, rejectedDetails := entry("  rejected")
				if width >= 112 {
					values := []string{"生产集群", namespace, tt.available, group, tags, version, origin}
					last := -1
					for i, label := range tt.header {
						col := column(heading, label)
						if col <= last || col != column(prod, values[i]) {
							t.Fatalf("宽版列顺序或对齐不正确：\n%s", got)
						}
						last = col
					}
					if len(prodDetails)+len(stagingDetails)+len(rejectedDetails) != 0 ||
						strings.Count(staging, "—") != 3 || strings.Count(rejected, "—") != 5 ||
						column(heading, tt.header[1]) != column(staging, tt.implicit) {
						t.Fatalf("宽版每条应为一行并保留缺值占位：\n%s", got)
					}
				} else {
					namespaceLabel, groupLabel, tagsLabel := tt.detailLabels[0], tt.detailLabels[1], tt.detailLabels[2]
					versionLabel, apiLabel := tt.detailLabels[3], tt.detailLabels[4]
					if width == 60 {
						if len(prodDetails) == 0 || prodDetails[0] != "    "+namespaceLabel+namespace ||
							len(stagingDetails) == 0 || stagingDetails[0] != "    "+namespaceLabel+tt.implicit ||
							len(rejectedDetails) == 0 || rejectedDetails[0] != "    "+namespaceLabel+"—" {
							t.Fatalf("窄版命名空间应显示在首条续行：\n%s", got)
						}
						prodDetails, stagingDetails, rejectedDetails = prodDetails[1:], stagingDetails[1:], rejectedDetails[1:]
						if strings.Contains(heading, tt.header[1]) {
							t.Fatalf("窄版表头不应显示命名空间列：\n%s", got)
						}
					} else if col := column(heading, tt.header[1]); col != column(prod, namespace) ||
						col != column(staging, tt.implicit) || col != column(rejected, "—") ||
						col >= column(heading, tt.header[2]) {
						t.Fatalf("中版命名空间应在名称和可用性之间对齐：\n%s", got)
					}
					for _, label := range tt.header[3:] {
						if strings.Contains(heading, label) {
							t.Fatalf("中窄版不应在表头显示次要字段：\n%s", got)
						}
					}
					want := "    " + groupLabel + group + "  " + tagsLabel + tags + "\n    " + versionLabel + version
					if width == 60 {
						want += "\n    "
					} else {
						want += "  "
					}
					want += apiLabel + origin
					if strings.Join(prodDetails, "\n") != want ||
						strings.Join(stagingDetails, "\n") != "    "+versionLabel+"v1.34.0  "+apiLabel+"—" ||
						strings.Join(rejectedDetails, "\n") != "    "+versionLabel+"—  "+apiLabel+"—" {
						t.Fatalf("中窄版应后置版本、地址，不补写空的分组与标签：\n%s", got)
					}
				}
				if col := column(heading, tt.header[2]); col != column(prod, tt.available) ||
					col != column(staging, tt.unknown) || col != column(rejected, tt.unavailable) {
					t.Errorf("可用性应左对齐：\n%s", got)
				}
				if strings.Count(got, "* ") != 2 {
					t.Errorf("仅全局默认条目应带标记：\n%s", got)
				}
			})
		}
	}
}

func TestCatalogListPrioritizesAvailabilityAt25Columns(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	const width = 25
	var out bytes.Buffer
	writeCatalogList(tableOutput{Writer: &out, width: width}, english, "", []directory.Item{
		{
			Entry:         catalog.Entry{Name: "production-with-a-long-name"},
			ConfigProblem: errors.New("invalid test configuration"),
		},
	})
	lines := strings.Split(out.String(), "\n")
	if len(lines) < 4 || strings.Join(strings.Fields(lines[3]), " ") != "productio… unavailable" {
		t.Fatalf("空间不足时应先保留完整的可用性：\n%s", &out)
	}
	for _, line := range lines {
		if cellWidth(line) > width {
			t.Errorf("输出超过 %d 个终端字格：%q", width, line)
		}
	}
}

func TestCatalogListClipsLongValues(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	row := directory.Item{
		Entry: catalog.Entry{
			Name: "生产e\u0301" + strings.Repeat("集群", 40), Group: "华东" + strings.Repeat("区域", 40),
			Tags:  []string{"支付" + strings.Repeat("核心", 40)},
			Probe: catalog.Probe{Version: "v1.35.0-" + strings.Repeat("build", 20)},
		},
		Namespace: "命名e\u0301" + strings.Repeat("空间", 40),
		Server:    "https://api." + strings.Repeat("longzone.", 15) + "invalid:6443/hidden-path",
	}
	for _, tt := range []struct {
		name string
		lang language
	}{{"zh-CN", simplifiedChinese}, {"en", english}} {
		for _, width := range []int{60, 80, 112, 120} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogList(tableOutput{Writer: &out, width: width}, tt.lang, "", []directory.Item{row})
				got := out.String()
				for _, line := range strings.Split(got, "\n") {
					if cellWidth(line) > width {
						t.Errorf("裁剪后仍超过 %d 个终端字格：%q", width, line)
					}
				}
				if strings.Count(got, "…") != 6 || strings.Contains(got, "hidden-path") {
					t.Errorf("长字段应各自裁剪，地址不得包含路径：\n%s", got)
				}
				for _, want := range []string{"生产e\u0301", "命名e\u0301", "华东", "支付", "v1.35.0", "https://api.", ":6443"} {
					if !strings.Contains(got, want) {
						t.Errorf("裁剪后缺少 %q：\n%s", want, got)
					}
				}
			})
		}
	}
}

func TestCatalogListHidesUnusedMetadataColumns(t *testing.T) {
	for _, terminal := range []struct {
		term, blank string
	}{
		{term: "dumb", blank: "-"},
		{term: "xterm-256color", blank: "—"},
	} {
		t.Run(terminal.term, func(t *testing.T) {
			t.Setenv("TERM", terminal.term)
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
					lines := strings.Split(out.String(), "\n")
					wantHeader, wantRow := "NAME NAMESPACE AVAILABILITY", "prod "+terminal.blank+" unknown"
					if tt.group != "" {
						wantHeader += " GROUP"
						wantRow += " " + tt.group
					}
					if len(tt.tags) != 0 {
						wantHeader += " TAGS"
						wantRow += " " + strings.Join(tt.tags, ", ")
					}
					wantHeader += " KUBERNETES VERSION API SERVER"
					wantRow += " " + terminal.blank + " " + terminal.blank
					if len(lines) < 4 || strings.Join(strings.Fields(lines[1]), " ") != wantHeader ||
						strings.Join(strings.Fields(lines[3]), " ") != wantRow {
						t.Fatalf("应仅隐藏完全没有值的可选列，并在末尾保留版本和地址的占位：\n%s", &out)
					}
				})
			}
		})
	}
}

type catalogListTestTTY struct {
	fakeTTY
	width int
}

func (tty *catalogListTestTTY) terminalWidth() int { return tty.width }

func TestCatalogListTTYKeepsPlainLayout(t *testing.T) {
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []directory.Item{
		{
			Entry:  catalog.Entry{ID: "prod", Name: "production", Probe: catalog.Probe{Time: now, Outcome: catalog.ProbePassed, Version: "v1.35.0"}},
			Server: "https://api.invalid:6443",
		},
		{Entry: catalog.Entry{Name: "staging", Probe: catalog.Probe{Time: now, Outcome: catalog.ProbeFailed}}},
		{Entry: catalog.Entry{Name: "unknown-review"}},
	}
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			allowTerminalColor(t)
			var plain bytes.Buffer
			writeCatalogListAt(tableOutput{Writer: &plain, width: width}, english, "prod", rows, now)
			if width == 80 {
				var pipe bytes.Buffer
				writeCatalogListAt(&pipe, english, "prod", rows, now)
				if pipe.String() != plain.String() {
					t.Errorf("非 TTY 无尺寸时应默认使用 80 列：\n%q", pipe.String())
				}
			}
			tty := &catalogListTestTTY{width: width}
			writeCatalogListAt(tty, english, "prod", rows, now)
			styled := tty.String()
			for _, want := range []string{sgrBold + "NAME", sgrBold + "production", sgrGreen + "available", sgrRed + "unavailable", sgrDim + "─"} {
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
			writeCatalogListAt(tty, english, "prod", rows, now)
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
