package ls

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func writeCatalogList(out io.Writer, lang i18n.Language, defaultID string, items []environment.Item) {
	writeCatalogListAt(out, lang, defaultID, items, time.Now())
}

func writeCatalogListAt(out io.Writer, lang i18n.Language, defaultID string, items []environment.Item, now time.Time) {
	_ = output.Human(output.New(out, nil, lang).Result(), catalogRows(defaultID, items, now, lang), printCatalog)
}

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
		lang                     i18n.Language
		header, detailLabels     []string
		implicit                 string
		available, last, invalid string
		legend, window, hint     string
	}{
		{"zh-CN", i18n.SimplifiedChinese,
			[]string{"名称", "命名空间", "可用性", "分组", "标签", "Kubernetes 版本", "API 地址"},
			[]string{"命名空间：", "分组：", "标签：", "Kubernetes 版本：", "API 地址："},
			"default（隐式）", "可用", "上次：可用", "配置无效",
			"* 表示全局默认", "过去 24 小时内的探测结果", "运行 kubenav probe 名称或ID 查看详情。"},
		{"en", i18n.English,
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
	writeCatalogList(tableOutput{Writer: &out, width: width}, i18n.English, "", []environment.Item{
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

func TestCatalogDuplicateNameBudget(t *testing.T) {
	t.Setenv("TERM", "xterm")
	var out bytes.Buffer
	tag := strings.Repeat("t", 26)
	row := environment.Item{
		Entry:     model.Entry{Name: strings.Repeat("n", 20), Group: strings.Repeat("g", 16), Tags: []string{tag}},
		Namespace: "team-alpha", Server: "https://api.example:6443",
	}
	writeCatalogList(tableOutput{Writer: &out, width: 120}, i18n.English, "", []environment.Item{row, row})
	if strings.Count(out.String(), tag) != 2 || !strings.Contains(out.String(), " #1") || !strings.Contains(out.String(), " #2") {
		t.Fatal(out.String())
	}
}

func TestCatalogListWideGroupLimit(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	var out bytes.Buffer
	row := environment.Item{
		Entry:     model.Entry{Name: "prod", Group: "abcdefghijklmnopqrstuvwxy"},
		Namespace: "ns", Server: "https://api.invalid:6443",
	}
	writeCatalogList(tableOutput{Writer: &out, width: 120}, i18n.English, "", []environment.Item{row})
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
		lang i18n.Language
	}{{"zh-CN", i18n.SimplifiedChinese}, {"en", i18n.English}} {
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
					writeCatalogList(tableOutput{Writer: &out, width: 120}, i18n.English, "", []environment.Item{row})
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
