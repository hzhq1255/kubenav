package ls

import (
	"bytes"
	"errors"
	"fmt"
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
