package ls

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type tableOutput struct {
	io.Writer
	width int
}

func (w tableOutput) TerminalWidth() int { return w.width }

type fakeTTY struct{ bytes.Buffer }

func (*fakeTTY) CLIColorEnabled() bool { return true }

func allowTerminalColor(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
}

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
	rows := []environment.Item{
		{
			Entry: model.Entry{
				ID: id, Name: "生产集群", Group: group, Tags: []string{"支付", "核心"},
				Context: "hidden-context", Description: "hidden-description",
				Probe: model.Probe{Time: now.Add(-time.Hour), Outcome: model.ProbePassed, Status: kube.Available, Version: version},
			},
			Namespace: namespace, User: "hidden-operator",
			Server: "https://hidden-user:hidden-password@api.invalid:6443/hidden-path?token=hidden-query#hidden-fragment",
		},
		{
			Entry: model.Entry{Name: "staging", Probe: model.Probe{
				Time: now.Add(-24 * time.Hour), Outcome: model.ProbePassed, Status: kube.Available, Version: "v1.34.0",
			}},
			Namespace: "default", NamespaceImplicit: true,
		},
		{
			Entry: model.Entry{Name: "rejected", Probe: model.Probe{
				Time: now.Add(-time.Hour), Outcome: model.ProbePassed, Status: kube.Available,
			}},
			ConfigProblem: errors.New("hidden-config-error"),
			Server:        "ssh://hidden-unsupported.invalid/hidden-path",
		},
	}
	for _, tt := range []struct {
		name                     string
		lang                     locale.Language
		header, detailLabels     []string
		implicit                 string
		available, last, invalid string
		legend, window, hint     string
	}{
		{"zh-CN", locale.SimplifiedChinese,
			[]string{"名称", "命名空间", "可用性", "分组", "标签", "Kubernetes 版本", "API 地址"},
			[]string{"命名空间：", "分组：", "标签：", "Kubernetes 版本：", "API 地址："},
			"default（隐式）", "可用", "上次：可用", "配置无效",
			"* 表示全局默认", "过去 24 小时内的探测结果", "运行 kubenav probe 名称或ID 查看详情。"},
		{"en", locale.English,
			[]string{"NAME", "NAMESPACE", "AVAILABILITY", "GROUP", "TAGS", "KUBERNETES VERSION", "API SERVER"},
			[]string{"Namespace: ", "Group: ", "Tags: ", "Kubernetes version: ", "API Server: "},
			"default (implicit)", "available", "last: available", "invalid config",
			"* = global default", "probes from the past 24 hours", "Run kubenav probe NAME|ID for details."},
	} {
		for _, width := range []int{60, 80, 112, 120} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogListAt(tableOutput{Writer: &out, width: width}, tt.lang, id, rows, now)
				got := out.String()
				lines := strings.Split(got, "\n")
				for _, line := range lines {
					if render.Width(line) > width || strings.HasSuffix(line, " ") {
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
					return render.Width(line[:index])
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
				namespaceLabel, groupLabel, tagsLabel := tt.detailLabels[0], tt.detailLabels[1], tt.detailLabels[2]
				versionLabel, apiLabel := tt.detailLabels[3], tt.detailLabels[4]
				if width >= 112 {
					coreLabels := []string{tt.header[0], tt.header[1], tt.header[2], tt.header[6]}
					coreValues := []string{"生产集群", namespace, tt.available, origin}
					last := -1
					for i, label := range coreLabels {
						col := column(heading, label)
						if col <= last || col != column(prod, coreValues[i]) {
							t.Fatalf("宽版核心列顺序或对齐不正确：\n%s", got)
						}
						last = col
					}
					optionalFit := true
					for _, label := range tt.header[3:6] {
						optionalFit = optionalFit && strings.Contains(heading, label)
					}
					if optionalFit {
						values := []string{"生产集群", namespace, tt.available, group, tags, version, origin}
						last = -1
						for i, label := range tt.header {
							col := column(heading, label)
							if col <= last || col != column(prod, values[i]) {
								t.Fatalf("宽版次列同排时顺序或对齐不正确：\n%s", got)
							}
							last = col
						}
						if len(prodDetails)+len(stagingDetails)+len(rejectedDetails) != 0 ||
							strings.Count(staging, "—") != 3 || strings.Count(rejected, "—") != 5 {
							t.Fatalf("宽版次列同排时不应另起续行：\n%s", got)
						}
					} else {
						for _, label := range tt.header[3:6] {
							if strings.Contains(heading, label) {
								t.Fatalf("宽版次列放不下时应全部移到续行：\n%s", got)
							}
						}
						if column(heading, tt.header[1]) != column(staging, tt.implicit) ||
							strings.Count(staging, "—") != 1 || strings.Count(rejected, "—") != 2 ||
							strings.Join(prodDetails, "\n") != "    "+groupLabel+group+"  "+tagsLabel+tags+"  "+versionLabel+version ||
							strings.Join(stagingDetails, "\n") != "    "+versionLabel+"v1.34.0" || len(rejectedDetails) != 0 {
							t.Fatalf("宽版核心同排、次列紧凑续行不正确：\n%s", got)
						}
					}
				} else {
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
						strings.Join(rejectedDetails, "\n") != "    "+apiLabel+"—" {
						t.Fatalf("中窄版应后置版本、地址，不补写空的分组与标签：\n%s", got)
					}
				}
				if col := column(heading, tt.header[2]); col != column(prod, tt.available) ||
					col != column(staging, tt.last) || col != column(rejected, tt.invalid) {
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
	writeCatalogList(tableOutput{Writer: &out, width: width}, locale.English, "", []environment.Item{
		{
			Entry:         model.Entry{Name: "production-with-a-long-name"},
			ConfigProblem: errors.New("invalid test configuration"),
		},
	})
	lines := strings.Split(out.String(), "\n")
	if len(lines) < 4 || !strings.HasSuffix(strings.Join(strings.Fields(lines[3]), " "), " invalid config") ||
		!strings.Contains(lines[3], "…") {
		t.Fatalf("空间不足时应先保留完整的可用性：\n%s", &out)
	}
	for _, line := range lines {
		if render.Width(line) > width {
			t.Errorf("输出超过 %d 个终端字格：%q", width, line)
		}
	}
}

func TestCatalogListWideGroupLimit(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	var out bytes.Buffer
	row := environment.Item{
		Entry:     model.Entry{Name: "prod", Group: "abcdefghijklmnopqrstuvwxy"},
		Namespace: "ns", Server: "https://api.invalid:6443",
	}
	writeCatalogList(tableOutput{Writer: &out, width: 120}, locale.English, "", []environment.Item{row})
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "prod") && strings.Contains(line, "abcdefghijklmnopq…") && strings.Contains(line, row.Server) {
			return
		}
	}
	t.Fatalf("宽屏同排时分组应限制为 18 格：\n%s", out.String())
}

func TestCatalogListClipsLongValues(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	row := environment.Item{
		Entry: model.Entry{
			Name: "生产e\u0301" + strings.Repeat("集群", 40), Group: "华东" + strings.Repeat("区域", 40),
			Tags:  []string{"支付" + strings.Repeat("核心", 40)},
			Probe: model.Probe{Version: "v1.35.0-" + strings.Repeat("build", 20)},
		},
		Namespace: "命名e\u0301" + strings.Repeat("空间", 40),
		Server:    "https://api." + strings.Repeat("longzone.", 15) + "invalid:6443/hidden-path",
	}
	for _, tt := range []struct {
		name string
		lang locale.Language
	}{{"zh-CN", locale.SimplifiedChinese}, {"en", locale.English}} {
		for _, width := range []int{60, 80, 112, 120} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogList(tableOutput{Writer: &out, width: width}, tt.lang, "", []environment.Item{row})
				got := out.String()
				for _, line := range strings.Split(got, "\n") {
					if render.Width(line) > width {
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
					row := environment.Item{Entry: model.Entry{Name: "prod", Group: tt.group, Tags: tt.tags}}
					var out bytes.Buffer
					writeCatalogList(tableOutput{Writer: &out, width: 120}, locale.English, "", []environment.Item{row})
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
					wantHeader += " API SERVER"
					wantRow += " " + terminal.blank
					if len(lines) < 4 || strings.Join(strings.Fields(lines[1]), " ") != wantHeader ||
						strings.Join(strings.Fields(lines[3]), " ") != wantRow {
						t.Fatalf("应隐藏完全没有值的可选列和版本列：\n%s", &out)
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

func TestCatalogListStatusDistinguishesCurrentAndHistorical(t *testing.T) {
	allowTerminalColor(t)
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []environment.Item{
		{Entry: model.Entry{Name: "cur-ok", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Available,
			Version: "v1.35.0", Outcome: model.ProbePassed}}, Server: "https://ok.invalid:6443"},
		{Entry: model.Entry{Name: "cur-auth", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Authentication, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{Name: "cur-identity", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Available, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{Name: "cur-forbidden", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Forbidden, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{Name: "migrated", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Available,
			Version: "v1.34.0", Outcome: model.ProbeUnknown}}},
		{Entry: model.Entry{Name: "expired-forbidden", Probe: model.Probe{Time: now.Add(-25 * time.Hour), Status: kube.Forbidden, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{Name: "expired-auth", Probe: model.Probe{Time: now.Add(-25 * time.Hour), Status: kube.Available, Outcome: model.ProbeFailed}}},
		{Entry: model.Entry{ID: "digest-auth", Name: "digest-auth",
			Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Available, Outcome: model.ProbeFailed}},
			ViewedDigest: "changed"},
		{Entry: model.Entry{Name: "never"}},
		{Entry: model.Entry{Name: "broken", Probe: model.Probe{Time: now.Add(-time.Hour), Status: kube.Available, Outcome: model.ProbePassed}},
			ConfigProblem: errors.New("hidden-config-error")},
	}
	for _, lang := range []struct {
		name                                                                                 string
		lang                                                                                 locale.Language
		title, available, auth, forbidden, lastOK, lastForbidden, lastAuth, invalid, unknown string
	}{
		{"zh-CN", locale.SimplifiedChinese, "受管条目", "可用", "认证失败", "权限不足", "上次：可用", "上次：权限不足", "上次：认证失败", "配置无效", "未知"},
		{"en", locale.English, "Managed entries", "available", "authentication failed", "permission denied", "last: available", "last: permission denied", "last: authentication failed", "invalid config", "unknown"},
	} {
		t.Run(lang.name, func(t *testing.T) {
			var plain bytes.Buffer
			writeCatalogListAt(tableOutput{Writer: &plain, width: 120}, lang.lang, "", rows, now)
			tty := &catalogListTestTTY{width: 120}
			writeCatalogListAt(tty, lang.lang, "", rows, now)
			styled := tty.String()
			sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
			if got := sgr.ReplaceAllString(styled, ""); got != plain.String() {
				t.Errorf("去色后布局应与纯文本一致：\n%s\n期望：\n%s", got, &plain)
			}
			if !strings.HasPrefix(styled, "\x1b[1m"+lang.title) {
				t.Errorf("标题应加粗：\n%q", styled)
			}
			line := func(name string) string {
				t.Helper()
				for _, candidate := range strings.Split(styled, "\n") {
					if strings.Contains(candidate, name) {
						return candidate
					}
				}
				t.Fatalf("缺少条目 %q：\n%s", name, styled)
				return ""
			}
			for _, tc := range []struct {
				name, label, style, forbiddenText string
			}{
				{"cur-ok", lang.available, "\x1b[32m", ""},
				{"cur-auth", lang.auth, "\x1b[31m", ""},
				{"cur-identity", lang.auth, "\x1b[31m", ""},
				{"cur-forbidden", lang.forbidden, "\x1b[33m", ""},
				{"migrated", lang.lastOK, "\x1b[32m", ""},
				{"expired-forbidden", lang.lastForbidden, "\x1b[33m", ""},
				{"expired-auth", lang.lastAuth, "\x1b[31m", ""},
				{"digest-auth", lang.lastAuth, "\x1b[31m", ""},
				{"broken", lang.invalid, "\x1b[31m", lang.lastOK},
			} {
				got := line(tc.name)
				if !strings.Contains(got, "\x1b[1m"+tc.name) || !strings.Contains(got, tc.style+tc.label) {
					t.Errorf("%s 缺少名称加粗或状态样式 %q：%q", tc.name, tc.style+tc.label, got)
				}
				if tc.forbiddenText != "" && strings.Contains(got, tc.forbiddenText) {
					t.Errorf("%s 不应被历史状态掩盖：%q", tc.name, got)
				}
			}
			plainStyle := regexp.MustCompile(`\x1b\[[0-9;]*m` + regexp.QuoteMeta(lang.unknown))
			never := line("never")
			if !strings.Contains(never, lang.unknown) || plainStyle.MatchString(never) {
				t.Errorf("无历史未知状态应保持中性：%q", never)
			}
			for _, version := range []string{"v1.35.0", "v1.34.0"} {
				if !strings.Contains(styled, version) || regexp.MustCompile(`\x1b\[[0-9;]*m`+regexp.QuoteMeta(version)).MatchString(styled) {
					t.Errorf("版本 %s 不应带状态颜色：%q", version, styled)
				}
			}
		})
	}
}

func TestCatalogListHidesAllEmptyVersionField(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []environment.Item{
		{Entry: model.Entry{Name: "上海生产集群-01", Probe: model.Probe{Time: now, Status: kube.Available, Outcome: model.ProbePassed}},
			Namespace: "production", Server: "https://api-prod-shanghai-01.example.invalid:6443"},
		{Entry: model.Entry{Name: "上海生产集群-02", Probe: model.Probe{Time: now, Status: kube.Available, Outcome: model.ProbePassed}},
			Namespace: "payments", Server: "https://api-prod-shanghai-02.example.invalid:6443"},
	}
	for _, lang := range []struct {
		name, versionLabel, apiLabel, namespaceLabel string
		lang                                         locale.Language
	}{
		{"zh-CN", "Kubernetes 版本", "API 地址", "命名空间", locale.SimplifiedChinese},
		{"en", "Kubernetes version", "API Server", "Namespace", locale.English},
	} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%d", lang.name, width), func(t *testing.T) {
				var out bytes.Buffer
				writeCatalogListAt(tableOutput{Writer: &out, width: width}, lang.lang, "", rows, now)
				got := out.String()
				if strings.Contains(got, lang.versionLabel) {
					t.Errorf("全空版本不应出现版本列或续行：\n%s", got)
				}
				for _, line := range strings.Split(got, "\n") {
					if render.Width(line) > width || strings.HasSuffix(line, " ") {
						t.Errorf("输出超过 %d 列或含行尾空格：%q", width, line)
					}
				}
				details := func(name string) []string {
					t.Helper()
					lines := strings.Split(got, "\n")
					for i, line := range lines {
						if !strings.Contains(line, name) {
							continue
						}
						var rows []string
						for _, next := range lines[i+1:] {
							if !strings.HasPrefix(next, "    ") {
								break
							}
							rows = append(rows, next)
						}
						return rows
					}
					t.Fatalf("缺少条目 %q：\n%s", name, got)
					return nil
				}
				switch width {
				case 60:
					for _, tc := range []struct{ name, namespace string }{
						{"上海生产集群-01", "production"}, {"上海生产集群-02", "payments"},
					} {
						lines := details(tc.name)
						if len(lines) != 2 || !strings.Contains(lines[0], lang.namespaceLabel+"："+tc.namespace) &&
							!strings.Contains(lines[0], lang.namespaceLabel+": "+tc.namespace) ||
							!strings.Contains(lines[1], lang.apiLabel) || !strings.Contains(lines[1], ":6443") ||
							!strings.Contains(lines[1], "…") {
							t.Errorf("%s 窄屏续行应省略空版本并保留端口：%q", tc.name, lines)
						}
					}
				case 80:
					for _, tc := range []struct{ name string }{{"上海生产集群-01"}, {"上海生产集群-02"}} {
						lines := details(tc.name)
						if len(lines) != 1 || !strings.Contains(lines[0], lang.apiLabel) || !strings.Contains(lines[0], ":6443") {
							t.Errorf("%s 中屏续行应只保留地址：%q", tc.name, lines)
						}
					}
				case 120:
					for _, server := range []string{"https://api-prod-shanghai-01.example.invalid:6443", "https://api-prod-shanghai-02.example.invalid:6443"} {
						if !strings.Contains(got, server) {
							t.Errorf("宽屏无版本时应完整显示地址 %q：\n%s", server, got)
						}
					}
				}
			})
		}
	}
}

func TestCatalogListKeepsVersionAlignmentWhenMixed(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	rows := []environment.Item{
		{Entry: model.Entry{Name: "with-version", Probe: model.Probe{Time: now, Status: kube.Available, Version: "v1.35.0", Outcome: model.ProbePassed}},
			Namespace: "team", Server: "https://with.invalid:6443"},
		{Entry: model.Entry{Name: "without-version", Probe: model.Probe{Time: now, Status: kube.Available, Outcome: model.ProbePassed}},
			Namespace: "team", Server: "https://without.invalid:6443"},
	}
	var wide bytes.Buffer
	writeCatalogList(tableOutput{Writer: &wide, width: 120}, locale.English, "", rows)
	lines := strings.Split(wide.String(), "\n")
	if !strings.Contains(lines[1], "KUBERNETES VERSION") {
		t.Fatalf("混合版本时宽屏应保留版本列：\n%s", &wide)
	}
	var withLine, withoutLine string
	for _, line := range lines {
		if strings.Contains(line, "with-version") && !strings.Contains(line, "without-version") {
			withLine = line
		}
		if strings.Contains(line, "without-version") {
			withoutLine = line
		}
	}
	if withLine == "" || withoutLine == "" || strings.Count(withoutLine, "—") != 1 ||
		render.Width(withLine[:strings.Index(withLine, "v1.35.0")]) != render.Width(withoutLine[:strings.Index(withoutLine, "—")]) {
		t.Fatalf("宽屏混合版本应对齐并用占位符保留缺值：\n%s", &wide)
	}
	var narrow bytes.Buffer
	writeCatalogList(tableOutput{Writer: &narrow, width: 80}, locale.English, "", rows)
	got := narrow.String()
	if !strings.Contains(got, "Kubernetes version: v1.35.0") ||
		strings.Count(got, "Kubernetes version:") != 1 {
		t.Fatalf("窄屏只为有版本的条目显示版本续行：\n%s", got)
	}
}

func TestCatalogListWidePreservesNameAndAPI(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	const (
		name    = "sample/上海生产集群-01"
		server  = "https://api-shanghai-01.example.invalid:6443"
		version = "v1.32.1"
	)
	rows := []environment.Item{{
		Entry: model.Entry{Name: name, Group: "platform", Tags: []string{"core", "prod"},
			Probe: model.Probe{Time: now.Add(-25 * time.Hour), Status: kube.Authentication,
				Version: version, Outcome: model.ProbeFailed}},
		Namespace: "production", Server: server,
	}}
	for _, width := range []int{112, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var out bytes.Buffer
			writeCatalogListAt(tableOutput{Writer: &out, width: width}, locale.English, "", rows, now)
			got := out.String()
			for _, line := range strings.Split(got, "\n") {
				if render.Width(line) > width {
					t.Errorf("输出超过 %d 列：%q", width, line)
				}
			}
			for _, want := range []string{name, "last: authentication failed", "https://", ":6443", version} {
				if !strings.Contains(got, want) {
					t.Errorf("width=%d 缺少 %q：\n%s", width, want, got)
				}
			}
			if width == 120 && !strings.Contains(got, server) {
				t.Errorf("120 列应完整显示地址：\n%s", got)
			}
			var continuation string
			for _, line := range strings.Split(got, "\n") {
				if strings.Contains(line, "Group: platform") {
					continuation = line
				}
			}
			if !strings.Contains(continuation, "Tags: core, prod") || !strings.Contains(continuation, "Kubernetes version: "+version) {
				t.Errorf("宽版次列应共用一条紧凑续行：\n%s", got)
			}
			if strings.Contains(got, "https:/…443") {
				t.Errorf("地址截断丢失协议或端口：\n%s", got)
			}
		})
	}
}

func TestCatalogListWideChineseSampleFitsOneRow(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	const (
		name   = "sample/上海生产集群-01"
		server = "https://api-shanghai-01.example.invalid:6443"
	)
	for _, tc := range []struct {
		name       string
		version    string
		fullAPI    bool
		withDetail bool
	}{
		{name: "with version", version: "v1.32.1"},
		{name: "without version", fullAPI: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := []environment.Item{{
				Entry: model.Entry{Name: name, Group: "platform", Tags: []string{"core", "prod"},
					Probe: model.Probe{Time: now.Add(-25 * time.Hour), Status: kube.Authentication,
						Version: tc.version, Outcome: model.ProbeFailed}},
				Namespace: "production", Server: server,
			}}
			var out bytes.Buffer
			writeCatalogListAt(tableOutput{Writer: &out, width: 120}, locale.SimplifiedChinese, "", rows, now)
			got := out.String()
			var row string
			for _, line := range strings.Split(got, "\n") {
				if strings.Contains(line, name) {
					row = line
				}
				if render.Width(line) > 120 {
					t.Errorf("输出超过 120 列：%q", line)
				}
				if strings.HasPrefix(line, "    分组：") || strings.HasPrefix(line, "    Kubernetes 版本：") {
					t.Errorf("可同排时不应另起次列续行：%q", line)
				}
			}
			for _, want := range []string{name, "production", "上次：认证失败", "platform", "core, prod", "https://", ":6443"} {
				if !strings.Contains(row, want) {
					t.Errorf("120 列样例缺少同排字段 %q：%q", want, row)
				}
			}
			if tc.version != "" && !strings.Contains(row, tc.version) {
				t.Errorf("版本应同排显示：%q", row)
			}
			if tc.fullAPI && !strings.Contains(row, server) {
				t.Errorf("无版本样例应完整显示地址：%q", row)
			}
			if !tc.fullAPI && strings.Contains(row, server) {
				t.Errorf("版本样例应中截地址以保持同排：%q", row)
			}
		})
	}
}
