package probe

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/testdata/clitest"
)

type layoutTTY struct {
	bytes.Buffer
	width int
}

func (t *layoutTTY) TerminalWidth() int  { return t.width }
func (*layoutTTY) CLIColorEnabled() bool { return true }
func withoutWhitespace(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
}

func TestProbeEmptyAndLongName(t *testing.T) {
	out := &layoutTTY{width: 60}
	o := Options{Output: output.New(out, nil, i18n.English)}
	o.writeProbeResults(nil)
	if out.Len() != 0 {
		t.Fatalf("空结果不应输出标题：%q", out.String())
	}
	t.Setenv("NO_COLOR", "1")
	name := strings.Repeat("研发", 24)
	o.writeProbeResults([]interaction.ProbeRow{{Name: name, Result: kube.Result{Status: kube.Available, Version: "v1.35.0"}}})
	for _, line := range strings.Split(out.String(), "\n") {
		if render.Width(line) > out.width {
			t.Fatalf("超宽：%q", line)
		}
	}
	for _, want := range []string{name, "Service: available", "Kubernetes version: v1.35.0"} {
		if !strings.Contains(withoutWhitespace(out.String()), withoutWhitespace(want)) {
			t.Fatalf("缺少 %q：%q", want, out.String())
		}
	}
}

func TestNetworkIdentityExplanation(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	out := &layoutTTY{width: 120}
	Options{Output: output.New(out, nil, i18n.English)}.writeProbeResults([]interaction.ProbeRow{{Name: "demo", Result: kube.Result{Status: kube.Network, Identity: kube.Network}}})
	if !strings.Contains(out.String(), "identity unconfirmed: network unavailable") {
		t.Fatal(out.String())
	}
}

func TestProbeResultsAtTerminalWidths(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120, 209, 273} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				out := &layoutTTY{width: width}
				draw := func() {
					Options{Output: output.New(out, nil, lang)}.writeProbeResults([]interaction.ProbeRow{
						{Name: "测试e\u0301", ID: "id-01", Result: kube.Result{Status: kube.Available,
							Identity: kube.Authentication, Version: "v1.35.0", ReviewAttempts: []kube.ReviewAttempt{
								{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 401},
							}}},
						{Name: "测试e\u0301", ID: "id-02", Err: environment.ErrEntryMissing},
						{Name: "研发", Result: kube.Result{Status: kube.Available, Identity: kube.UnsupportedReview,
							ReviewAttempts: []kube.ReviewAttempt{
								{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 410}, {Version: "v1alpha1", HTTPStatus: 405},
							}}},
					})
				}
				wants := []string{"id-01", "id-02", lang.Text("Service"), lang.Text("available"), "v1.35.0",
					lang.Text("identity authentication failed"), "v1:404 → v1beta1:401", lang.Text("selected entry no longer exists")}
				reason := "identity unconfirmed: none of the review endpoints are supported"
				if lang == i18n.SimplifiedChinese {
					reason = "身份未确认：尝试的检查接口均不受支持"
				}
				wants = append(wants, reason, "v1:404 → v1beta1:410 → v1alpha1:405")
				draw()
				styled := out.String()
				plain := clitest.Plain(styled)
				if width >= 209 && !strings.Contains(strings.Split(plain, "\n")[1], lang.Text("Identity check")) {
					t.Error("宽屏未并排列出身份检查结果")
				}
				if !strings.HasPrefix(plain, "◆ KubeNav") || !strings.Contains(plain, "────") {
					t.Error("缺少统一标题与分隔线")
				}
				if styled == plain {
					t.Error("彩色终端没有标题或语义样式")
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width || strings.HasSuffix(line, " ") || strings.ContainsAny(line, "┌│\t") {
						t.Errorf("行 %q 不符合 %d 字格布局", line, width)
					}
				}
				for _, want := range wants {
					if !strings.Contains(withoutWhitespace(plain), withoutWhitespace(want)) {
						t.Errorf("缺少 %q：\n%s", want, plain)
					}
				}
				for _, noColor := range []string{"", "1"} {
					t.Run("NO_COLOR="+noColor, func(t *testing.T) {
						t.Setenv("NO_COLOR", noColor)
						out.Reset()
						draw()
						if got := out.String(); got != plain {
							t.Errorf("关闭颜色改变了文本：\n%s\n预期：\n%s", got, plain)
						}
					})
				}
			})
		}
	}
}

func TestProbeIdentityAfterFallback(t *testing.T) {
	for _, tc := range []struct {
		code           int
		identity, want string
	}{
		{401, kube.Authentication, "identity authentication failed"},
		{201, kube.Authentication, "identity authentication failed"}, // 匿名身份
		{403, kube.Forbidden, "permission denied"},
		{0, kube.Timeout, "timeout"},
		{201, kube.Verified, "identity verified"},
	} {
		var out bytes.Buffer
		result := kube.Result{Status: kube.Available, Identity: tc.identity, ReviewAttempts: []kube.ReviewAttempt{
			{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: tc.code},
		}}
		Options{Output: output.New(&out, nil, i18n.English)}.writeProbeResults([]interaction.ProbeRow{{Name: "lab", Result: result}})
		text := out.String()
		if !strings.Contains(text, "Identity check: "+tc.want) || strings.Contains(text, "unconfirmed") || strings.Contains(text, "\x1b") {
			t.Errorf("回退后 %d/%s：%q", tc.code, tc.identity, text)
		}
	}
}
