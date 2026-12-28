package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type mixedTargets struct {
	environment.Directory
	probe.Observation
}

func (mixedTargets) Entries() ([]model.Entry, error) {
	return []model.Entry{{ID: "missing", Name: "broken"}, {ID: "live", Name: "available"}}, nil
}

func (mixedTargets) ProbeEntry(_ context.Context, id string, timeout time.Duration) (kube.Result, error) {
	if id == "live" && timeout == time.Minute {
		return kube.Result{Status: kube.Available}, errors.New("private save error")
	}
	return kube.Result{}, errors.New("private read error")
}

func TestHumanBatchRendersAllRowsBeforeReturningFailure(t *testing.T) {
	var out bytes.Buffer
	targets := mixedTargets{}
	cmd := New(Options{Directory: targets, Observation: targets, Out: &out, Lang: locale.English})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"--all", "--timeout", "1m"})
	err := cmd.Execute()
	if err == nil || err.Error() != "one or more checks did not succeed" || strings.Contains(out.String(), "private") {
		t.Fatalf("err=%v output=%q", err, out.String())
	}
	text := out.String()
	for _, want := range []string{"Probe results", "broken", "Service: not checked", "Problem: cannot probe this target",
		"available", "Service: available", "Problem: could not save probe history"} {
		_, rest, ok := strings.Cut(text, want)
		if !ok {
			t.Fatalf("缺少或顺序错误 %q：%q", want, out.String())
		}
		text = rest
	}
}

func TestMachineBatchSeparatesResultsAndDiagnostics(t *testing.T) {
	var out bytes.Buffer
	targets := mixedTargets{}
	cmd := New(Options{Directory: targets, Observation: targets, Out: &out})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"--all", "--timeout", "1m", "-o", "json"})
	var lines Diagnostics
	if err := cmd.Execute(); !errors.As(err, &lines) || len(lines) != 2 ||
		!strings.HasPrefix(lines[0], "missing: ") || !strings.HasPrefix(lines[1], "live: ") ||
		strings.Contains(err.Error()+out.String(), "private") {
		t.Fatal("应按目标顺序返回两条脱敏诊断")
	}
	var rows []protocol.Probe
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 ||
		rows[0].ID == nil || *rows[0].ID != "live" || !rows[0].Success {
		t.Fatal("只应输出已取得的实时结果，保存失败不应改变结论")
	}
}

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
	o := Options{Out: out, Lang: locale.English}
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

func TestProbeResultsAtTerminalWidths(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				out := &layoutTTY{width: width}
				draw := func() {
					Options{Out: out, Lang: lang}.writeProbeResults([]interaction.ProbeRow{
						{Name: "测试e\u0301", ID: "id-01", Result: kube.Result{Status: kube.Available,
							Identity: kube.Authentication, Version: "v1.35.0", ReviewAttempts: []kube.ReviewAttempt{
								{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 401},
							}}},
						{Name: "测试e\u0301", ID: "id-02", Err: errors.New("selected entry no longer exists")},
					})
				}
				wants := []string{"id-01", "id-02", lang.Text("Service"), lang.Text("available"), "v1.35.0",
					lang.Text("identity authentication failed"), "v1:404 → v1beta1:401", lang.Text("selected entry no longer exists")}
				draw()
				styled := out.String()
				plain := view.StripStyle(styled)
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
