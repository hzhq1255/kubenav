package locale_test

import (
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
)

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
