package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func TestProbeDiagnosticUsesErrorIdentity(t *testing.T) {
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		a := app{lang: lang}
		for _, reason := range []error{activation.ErrSourceChanged, probe.ErrConfigChanged} {
			row := interaction.NewProbeRow(a.lang, "", "", kube.Result{}, fmt.Errorf("private-detail: %w", reason))
			if row.Err == nil || row.Err.Error() != lang.Text(reason.Error()) {
				t.Error("包装后的错误只应显示固定诊断")
			}
			row = interaction.NewProbeRow(a.lang, "", "", kube.Result{}, errors.New(reason.Error()))
			if row.Err == nil || row.Err.Error() != lang.Text("cannot probe this target") {
				t.Error("不能通过下游错误文案推断错误类型")
			}
		}
	}
}

type lateCancelProbe struct {
	probe.Observation
	cancel func()
	err    error
}

func TestProbeMachineInvalidOptions(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{
		{"probe", "-o", "table"}, {"probe", "--output="}, {"probe", "-o", "xml"},
		{"probe", "entry", "--all", "-o", "json"}, {"probe", "--output=yaml", "--timeout", "61s"},
	} {
		var out, diag bytes.Buffer
		input := strings.NewReader("1\n")
		if code := Execute(args, input, &out, &diag); code != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 2 {
			t.Errorf("无效参数 %v: exit=%d stdout=%d stderr=%d", args, code, out.Len(), diag.Len())
		}
	}
}

func TestProbeMachineKeepsResultOnSaveFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out bytes.Buffer
	a := app{observation: lateCancelProbe{cancel: cancel, err: errors.New("private-db-detail")}, out: &out, lang: locale.English}
	id := strings.Repeat("c", 32)
	err := a.probeEntries(ctx, []model.Entry{{ID: id, Name: "first"}}, time.Second, catalogOutputJSON)
	if err == nil || !strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), "save probe history") ||
		strings.Contains(err.Error()+out.String(), "private-db-detail") {
		t.Fatal("保存错误必须按目标脱敏，且不能吞掉失败")
	}
	var rows []machineProbe
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || !rows[0].Success ||
		rows[0].ID == nil || *rows[0].ID != id || rows[0].Service.Status != "available" {
		t.Fatal("历史保存失败不应丢失或改变探测结论")
	}
}

type failedProbeDirectory struct{ environment.Directory }

func (failedProbeDirectory) Entries() ([]model.Entry, error) {
	return nil, errors.New("private-entries")
}

func (failedProbeDirectory) Item(string) (environment.Item, error) {
	return environment.Item{}, errors.New("private-item")
}

type failedProbeCatalog struct{ failedProbeDirectory }

func (failedProbeCatalog) Catalog() ([]environment.Item, error) {
	return nil, errors.New("private-catalog")
}

func TestProbeTargetReadDiagnostics(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.directory = failedProbeDirectory{a.directory}
	d, quit := startTestUI(t, a)
	for _, key := range []string{"p", "P"} {
		d.expect("not probed")
		d.typeText(key)
		d.expect("cannot read probe targets")
		if text, _ := d.snapshot(); strings.Contains(text, "private-") {
			t.Fatal("目标读取错误暴露下游文本")
		}
		d.press(tcell.KeyEscape)
	}
	quit()
	a.directory = failedProbeCatalog{}
	for _, args := range [][]string{{"Alpha"}, {"--all"}, {"--all", "-o", "json"}} {
		cmd := a.newProbeCommand()
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != interaction.ErrProbeTargets {
			t.Fatalf("目标读取未返回安全诊断：%v", args)
		}
	}
}

type failedProbeReload struct{ environment.Directory }

func (failedProbeReload) Catalog() ([]environment.Item, error) {
	return nil, errors.New("private-reload-path")
}

func TestProbeReloadDiagnosticKeepsResult(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.observation = lateCancelProbe{cancel: func() {}}
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.directory = failedProbeReload{a.directory} })
	d.typeText("p")
	d.expect("Service", "available")
	text, _ := d.snapshot()
	if strings.Contains(text, "private-reload-path") || !strings.Contains(text, "Could not reload the library") {
		t.Error("探测后刷新失败应显示安全提示并保留已完成结果")
	}
	d.press(tcell.KeyEscape)
	quit()
}

func TestProbeHumanDiagnosticsOmitPrivateErrors(t *testing.T) {
	for _, result := range []kube.Result{{}, {Status: kube.Available}} {
		var out bytes.Buffer
		a := app{out: &out, lang: locale.English}
		rows := []interaction.ProbeRow{interaction.NewProbeRow(a.lang, "first", "", result, errors.New("private-detail\nsecond"))}
		err := a.finishProbes(rows, catalogOutputTable, false)
		doc := (&terminalUI{backend: a.tuiBackend()}).probeDocument(rows, 1)
		want := "cannot probe this target"
		if result.Status != "" {
			want = "could not save probe history"
		}
		for _, text := range []string{out.String(), fmt.Sprint(err), fmt.Sprint(doc)} {
			if strings.Contains(text, "private-detail") || !strings.Contains(text, want) {
				t.Errorf("诊断未脱敏或缺少分类 %q", want)
			}
		}
	}
}

func TestProbeMachineDiagnosticLines(t *testing.T) {
	env, _, _ := importListFixtures(t)
	items := entries(t, env.store)
	for _, item := range items {
		put(t, env.store.Path(item.ID), "private-broken-yaml")
	}
	var out, diag bytes.Buffer
	code := Execute([]string{"probe", "--all", "-o", "json"}, strings.NewReader(""), &out, &diag)
	lines := strings.Split(strings.TrimSpace(diag.String()), "\n")
	if code != 1 || out.Len() != 0 || len(lines) != 2 || strings.ContainsAny(diag.String(), "�\x1b") {
		t.Fatalf("应逐目标输出两行纯文本诊断：exit=%d lines=%d", code, len(lines))
	}
	for _, item := range items {
		if strings.Contains(lines[0], item.ID) == strings.Contains(lines[1], item.ID) {
			t.Fatal("每项 ID 应仅出现在自己的诊断行")
		}
	}
}

func TestProbeMachineStatusCodes(t *testing.T) {
	isolate(t)
	var schema struct {
		Defs map[string]struct {
			Properties map[string]struct{ Enum []string }
		} `json:"$defs"`
	}
	if err := json.Unmarshal([]byte(invoke(t, "", "probe", "--schema")), &schema); err != nil {
		t.Fatal(err)
	}
	checkEnum := func(typ, field string, values []string) {
		t.Helper()
		enum := schema.Defs[typ].Properties[field].Enum
		slices.Sort(enum)
		slices.Sort(values)
		if !slices.Equal(enum, values) {
			t.Errorf("%s.%s: Schema %v 与输出 %v 不一致", typ, field, enum, values)
		}
	}
	var services, identities []string
	for status, code := range map[string]string{
		kube.Available: "available", kube.Authentication: "authenticationFailed", kube.Forbidden: "permissionDenied",
		kube.InvalidServiceResponse: "invalidServiceResponse", kube.UnexpectedServiceStatus: "unexpectedServiceStatus",
		kube.Invalid: "invalidConfig", kube.TLSError: "tlsError", kube.Timeout: "timeout",
		kube.Network: "networkUnavailable", kube.ExternalAuth: "externalAuthenticationRequired",
	} {
		item := probeObject(interaction.ProbeRow{Result: kube.Result{Status: status}})
		services = append(services, item.Service.Status)
		if item.Service.Status != code || item.Success != (status == kube.Available) {
			t.Errorf("服务状态 %q: %+v", status, item)
		}
	}
	for status, code := range map[string]string{
		"": "notChecked", kube.Verified: "verified", kube.Unverified: "unverified", kube.Authentication: "failed",
		kube.Forbidden: "permissionDenied", kube.UnsupportedReview: "unsupported", kube.TLSError: "tlsError",
		kube.Timeout: "timeout", kube.Network: "networkUnavailable", kube.Invalid: "invalidConfig",
		kube.InvalidReviewResponse: "invalidReviewResponse", kube.ReviewServerError: "reviewServerError",
		kube.UnexpectedReviewStatus: "unexpectedReviewStatus",
	} {
		item := probeObject(interaction.ProbeRow{Result: kube.Result{Status: kube.Available, Identity: status}})
		identities = append(identities, item.Authentication.Status)
		if item.Authentication.Status != code || item.Success != (status != kube.Authentication) {
			t.Errorf("认证状态 %q: %+v", status, item)
		}
	}
	checkEnum("machineProbeService", "status", services)
	checkEnum("machineProbeAuthentication", "status", identities)
	checkEnum("machineProbeAttempt", "apiVersion", []string{"v1", "v1beta1", "v1alpha1"})
}

func (p lateCancelProbe) ProbeEntry(context.Context, string, time.Duration) (kube.Result, error) {
	// 用例返回前模拟用户按键，结果已经由发布阶段确定。
	p.cancel()
	return kube.Result{Status: kube.Available}, p.err
}

func TestProbeCancellationBeforeSaveKeepsResponse(t *testing.T) {
	for _, format := range []catalogOutputFormat{catalogOutputTable, catalogOutputJSON} {
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		a := app{observation: lateCancelProbe{cancel: cancel, err: context.Canceled}, out: &out, lang: locale.English}
		err := a.probeEntries(ctx, []model.Entry{{Name: "first"}, {Name: "second"}}, time.Second, format)
		cancel()
		if err == nil || !strings.Contains(out.String(), "first") || strings.Contains(out.String(), "second") ||
			!strings.Contains(out.String(), "available") || !strings.Contains(out.String()+err.Error(), "save probe history") {
			t.Fatalf("保存前取消应保留实时结果并停止下一项：%s %v", out.String(), err)
		}
	}
}

func TestProbeResultExitDecision(t *testing.T) {
	for _, test := range []struct {
		label, service, identity, failure string
	}{
		{"身份已认证", kube.Available, kube.Verified, ""},
		{"身份未检查", kube.Available, "", ""},
		{"身份接口不可用", kube.Available, kube.UnsupportedReview, ""},
		{"身份检查权限不足", kube.Available, kube.Forbidden, ""},
		{"身份检查超时", kube.Available, kube.Timeout, ""},
		{"身份检查服务错误", kube.Available, kube.ReviewServerError, ""},
		{"身份认证失败", kube.Available, kube.Authentication, "探测失败：认证失败"},
		{"服务认证失败", kube.Authentication, kube.Verified, "探测失败：认证失败"},
		{"服务权限不足", kube.Forbidden, kube.Verified, "探测失败：权限不足"},
		{"服务超时优先", kube.Timeout, kube.Authentication, "探测失败：超时"},
		{"服务响应无效", kube.InvalidServiceResponse, kube.Verified, "探测失败：服务响应无效"},
		{"意外服务状态", kube.UnexpectedServiceStatus, kube.Verified, "探测失败：服务返回意外 HTTP 状态"},
		{"需要外部认证", kube.ExternalAuth, "", "探测失败：需要外部认证"},
	} {
		t.Run(test.label, func(t *testing.T) {
			a := app{lang: locale.SimplifiedChinese}
			err := a.probeResultError(kube.Result{Status: test.service, Identity: test.identity})
			if err == nil && test.failure != "" || err != nil && err.Error() != test.failure {
				t.Fatalf("退出原因不匹配: got %v, want %q", err, test.failure)
			}
		})
	}
}

func TestProbeStatusTranslationsCanFilterHistory(t *testing.T) {
	for display, want := range map[string]string{
		"可用":             kube.Available,
		"服务可用":           kube.Available, // 旧值继续可用
		"服务响应无效":         kube.InvalidServiceResponse,
		"服务返回意外 HTTP 状态": kube.UnexpectedServiceStatus,
		"身份检查接口不可用":      kube.UnsupportedReview,
	} {
		if got := locale.SimplifiedChinese.CanonicalProbeStatus(display); got != want {
			t.Errorf("状态筛选 %q = %q, want %q", display, got, want)
		}
	}
}

func TestLateProbeCancellationKeepsPublicationResult(t *testing.T) {
	for _, test := range []struct {
		label, want string
		targets     []model.Entry
		writeErr    error
	}{
		{"成功不报取消", kube.Available, []model.Entry{{Name: "first"}}, nil},
		{"保留写库错误", "could not save probe history", []model.Entry{{Name: "first"}}, errors.New("write failed")},
		{"保留批次已完成项", kube.Available, []model.Entry{{Name: "first"}, {Name: "second"}}, nil},
	} {
		t.Run(test.label, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var out bytes.Buffer
			a := app{observation: lateCancelProbe{cancel: cancel, err: test.writeErr}, out: &out, lang: locale.English}
			err := a.probeEntries(ctx, test.targets, time.Second, catalogOutputTable)
			got := out.String()
			if (err != nil) != (test.writeErr != nil) || errors.Is(err, context.Canceled) ||
				!strings.Contains(got, "first") || !strings.Contains(got, test.want) || strings.Contains(got, "second") {
				t.Fatalf("迟到取消覆盖了用例结果: output=%q, err=%v", got, err)
			}
			if !strings.HasPrefix(got, "Probe results\n") || strings.Contains(got, "┌") {
				t.Fatalf("探测输出应是单份低边框列表: output=%q", got)
			}
		})
	}
}
