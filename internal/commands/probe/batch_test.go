package probe_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type lateCancelProbe struct {
	probe.Observation
	cancel func()
	err    error
}

type probeTargets struct {
	environment.Directory
	entries []model.Entry
}

func (d probeTargets) Entries() ([]model.Entry, error) { return d.entries, nil }

func runProbeBatch(ctx context.Context, a probecmd.Options, entries []model.Entry, format output.Format) error {
	a.Directory = probeTargets{entries: entries}
	cmd := probecmd.New(a)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	args := []string{"--all", "--timeout", "1s"}
	if format == output.JSON {
		args = append(args, "-o", "json")
	}
	cmd.SetArgs(args)
	return cmd.ExecuteContext(ctx)
}

type fixedProbe struct {
	probe.Observation
	result kube.Result
	err    error
}

func (p fixedProbe) ProbeEntry(context.Context, string, time.Duration) (kube.Result, error) {
	return p.result, p.err
}

func TestProbeMachineKeepsResultOnSaveFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out bytes.Buffer
	a := probecmd.Options{Observation: lateCancelProbe{cancel: cancel, err: errors.New("private-db-detail")}, Output: output.New(&out, nil, locale.English)}
	id := strings.Repeat("c", 32)
	err := runProbeBatch(ctx, a, []model.Entry{{ID: id, Name: "first"}}, output.JSON)
	if err == nil || !strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), "save probe history") ||
		strings.Contains(err.Error()+out.String(), "private-db-detail") {
		t.Fatal("保存错误必须按目标脱敏，且不能吞掉失败")
	}
	var rows []protocol.Probe
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || !rows[0].Success ||
		rows[0].ID == nil || *rows[0].ID != id || rows[0].Service.Status != "available" {
		t.Fatal("历史保存失败不应丢失或改变探测结论")
	}
}

func (p lateCancelProbe) ProbeEntry(context.Context, string, time.Duration) (kube.Result, error) {
	// 用例返回前模拟用户按键，结果已经由发布阶段确定。
	p.cancel()
	return kube.Result{Status: kube.Available}, p.err
}

func TestProbeCancellationBeforeSaveKeepsResponse(t *testing.T) {
	for _, format := range []output.Format{output.Table, output.JSON} {
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		calls := 0
		stop := func() {
			calls++
			cancel()
		}
		a := probecmd.Options{Observation: lateCancelProbe{cancel: stop, err: context.Canceled}, Output: output.New(&out, nil, locale.English)}
		err := runProbeBatch(ctx, a, []model.Entry{{Name: "first"}, {Name: "second"}}, format)
		cancel()
		if calls != 1 {
			t.Fatalf("取消后应停止探测，实际调用 %d 次", calls)
		}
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
			a := probecmd.Options{Output: output.New(&bytes.Buffer{}, nil, locale.SimplifiedChinese), Observation: fixedProbe{
				result: kube.Result{Status: test.service, Identity: test.identity},
			}}
			err := runProbeBatch(t.Context(), a, []model.Entry{{Name: "first"}}, output.Table)
			if interaction.ErrorText(a.Lang, err, "operation failed") != test.failure {
				t.Fatalf("退出原因不匹配: got %v, want %q", err, test.failure)
			}
		})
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
			calls := 0
			stop := func() {
				calls++
				cancel()
			}
			a := probecmd.Options{Observation: lateCancelProbe{cancel: stop, err: test.writeErr}, Output: output.New(&out, nil, locale.English)}
			err := runProbeBatch(ctx, a, test.targets, output.Table)
			if calls != 1 {
				t.Fatalf("迟到取消后应停止探测，实际调用 %d 次", calls)
			}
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

func TestCLIProbeHumanDiagnosticsOmitPrivateErrors(t *testing.T) {
	for _, result := range []kube.Result{{}, {Status: kube.Available}} {
		var out bytes.Buffer
		a := probecmd.Options{Output: output.New(&out, nil, locale.English), Observation: fixedProbe{
			result: result, err: errors.New("private-detail\nsecond"),
		}}
		err := runProbeBatch(t.Context(), a, []model.Entry{{Name: "first"}}, output.Table)
		want := "cannot probe this target"
		if result.Status != "" {
			want = "could not save probe history"
		}
		for _, text := range []string{out.String(), fmt.Sprint(err)} {
			if strings.Contains(text, "private-detail") || !strings.Contains(text, want) {
				t.Errorf("诊断未脱敏或缺少分类 %q", want)
			}
		}
	}
}
