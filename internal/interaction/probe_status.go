package interaction

import (
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// ProbeStatuses 按筛选菜单顺序返回独立的候选列表。
func ProbeStatuses() []string {
	return []string{
		"not probed", kube.Available, kube.Authentication, kube.Forbidden, kube.TLSError,
		kube.Network, kube.Timeout, kube.Invalid, kube.ExternalAuth, kube.InvalidServiceResponse, kube.UnexpectedServiceStatus,
		kube.Unverified, kube.UnsupportedReview, kube.InvalidReviewResponse, kube.ReviewServerError, kube.UnexpectedReviewStatus,
	}
}

func CanonicalProbeStatus(l locale.Language, value string) string {
	if l == locale.SimplifiedChinese {
		// 旧脚本仍可能传入改名前的状态值。
		if value == "服务可用" {
			return kube.Available
		}
		for _, status := range ProbeStatuses() {
			if value == l.Text(status) {
				return status
			}
		}
	}
	return value
}

// 探测表使用短标签，筛选器和诊断沿用完整译文。
func ProbeStatusText(l locale.Language, status string) string {
	if status == kube.UnexpectedServiceStatus {
		return presentation.Bilingual(l, status, "意外 HTTP 状态")
	}
	return l.Text(status)
}
