package interaction_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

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
