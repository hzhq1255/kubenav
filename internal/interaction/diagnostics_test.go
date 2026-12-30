package interaction_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func TestProbeReviewTextTerminalModes(t *testing.T) {
	attempts := []kube.ReviewAttempt{{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1"}}
	if got := interaction.ProbeReviewText(attempts, false); got != "v1:404 → v1beta1:—" {
		t.Errorf("普通终端：%q", got)
	}
	if got := interaction.ProbeReviewText(attempts, true); got != "v1:404 -> v1beta1:-" {
		t.Errorf("简化终端：%q", got)
	}
}

func TestProbeDiagnosticUsesErrorIdentity(t *testing.T) {
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, reason := range []error{activation.ErrSourceChanged, probe.ErrConfigChanged} {
			row := interaction.NewProbeRow(lang, "", "", kube.Result{}, fmt.Errorf("private-detail: %w", reason))
			if row.Err == nil || row.Err.Error() != lang.Text(reason.Error()) {
				t.Error("包装后的错误只应显示固定诊断")
			}
			row = interaction.NewProbeRow(lang, "", "", kube.Result{}, errors.New(reason.Error()))
			if row.Err == nil || row.Err.Error() != lang.Text("cannot probe this target") {
				t.Error("不能通过下游错误文案推断错误类型")
			}
		}
	}
}

func TestRepairErrorsKeepCauseWithoutExposingDetails(t *testing.T) {
	if got := interaction.RepairPreviewError(fmt.Errorf("read: %w", context.Canceled)); got != interaction.ErrCancelled {
		t.Fatalf("预览取消分类错误：%v", got)
	}
	if got := interaction.RepairPreviewError(fmt.Errorf("read: %w", importing.ErrRepairNotNeeded)); got != importing.ErrRepairNotNeeded {
		t.Fatalf("已恢复条目应保留无需修复的诊断：%v", got)
	}
	cause := errors.New("synthetic-private-path")
	for _, err := range []error{interaction.RepairPreviewError(cause), interaction.RepairCommitError(cause)} {
		if !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) ||
			strings.Contains(locale.SimplifiedChinese.Localize(err).Error(), cause.Error()) {
			t.Fatal("修复错误应保留原始原因，且两种语言均不得展示私有内容")
		}
	}
}
