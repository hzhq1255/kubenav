package interaction

import (
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type ProbeRow struct {
	Name, ID string
	Result   kube.Result
	Err      error
}

func NewProbeRow(name, id string, result kube.Result, err error) ProbeRow {
	// 只展示固定诊断，不把存储错误中的路径或下游正文交给任何渲染器。
	if err != nil {
		switch reason := errs.Primary(err); reason {
		case probe.ErrConfigChanged, activation.ErrSourceChanged:
			err = errs.Wrap(err, reason.Error())
		default:
			message := "cannot probe this target"
			if result.Status != "" {
				message = "could not save probe history"
			}
			err = errs.Wrap(err, message)
		}
	}
	return ProbeRow{Name: name, ID: id, Result: result, Err: err}
}

// ProbeIdentityField 只解释本次身份检查，保留历史筛选使用的状态名称。
func ProbeIdentityField(l i18n.Language, identity string, terminal bool) DetailField {
	message := identity
	switch identity {
	case kube.Network:
		if terminal {
			message = "identity unconfirmed: network unavailable"
		}
	case kube.Authentication:
		message = "identity authentication failed"
	case kube.UnsupportedReview:
		message = "identity unconfirmed: none of the review endpoints are supported"
	}
	return DetailField{Label: "Identity check", Value: l.Text(message), Role: IdentityRole(identity)}
}

func ProbeReviewText(attempts []kube.ReviewAttempt, dumb bool) string {
	parts := make([]string, 0, len(attempts))
	delimiter, blank := " → ", "—"
	if dumb {
		delimiter, blank = " -> ", "-"
	}
	for _, attempt := range attempts {
		status := blank
		if attempt.HTTPStatus != 0 {
			status = strconv.Itoa(attempt.HTTPStatus)
		}
		parts = append(parts, attempt.Version+":"+status)
	}
	return strings.Join(parts, delimiter)
}
