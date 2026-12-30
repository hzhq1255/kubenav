package interaction_test

import (
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestProbeStatusTranslationsCanFilterHistory(t *testing.T) {
	if got := interaction.CanonicalProbeStatus(locale.English, "服务可用"); got != "服务可用" {
		t.Fatalf("英文筛选误接受中文旧别名：%q", got)
	}
	for display, want := range map[string]string{
		"可用":             kube.Available,
		"服务可用":           kube.Available, // 旧值继续可用
		"服务响应无效":         kube.InvalidServiceResponse,
		"服务返回意外 HTTP 状态": kube.UnexpectedServiceStatus,
		"身份检查接口不可用":      kube.UnsupportedReview,
	} {
		if got := interaction.CanonicalProbeStatus(locale.SimplifiedChinese, display); got != want {
			t.Errorf("状态筛选 %q = %q, want %q", display, got, want)
		}
	}
}

func TestProbeStatusDisplayAndFilterNames(t *testing.T) {
	zh := locale.SimplifiedChinese
	if interaction.ProbeStatusText(zh, kube.UnexpectedServiceStatus) != "意外 HTTP 状态" ||
		zh.Text(kube.UnexpectedServiceStatus) != "服务返回意外 HTTP 状态" ||
		interaction.CanonicalProbeStatus(zh, "意外 HTTP 状态") != "意外 HTTP 状态" {
		t.Fatal("表格短标签与筛选名称必须分别处理")
	}
	// 固定 v0.6.0 菜单的值和顺序，避免候选与状态常量一起变化时漏报。
	want := []string{
		"not probed", "available", "authentication failed", "permission denied", "TLS error",
		"network unavailable", "timeout", "invalid config", "external authentication required",
		"invalid service response", "unexpected service HTTP status", "identity unverified",
		"identity review API unavailable", "invalid identity review response",
		"identity review server error", "unexpected identity review HTTP status",
	}
	if got := interaction.ProbeStatuses(); !slices.Equal(got, want) {
		t.Fatalf("筛选候选或顺序变化：got %q, want %q", got, want)
	}
	for _, status := range want {
		if interaction.CanonicalProbeStatus(zh, zh.Text(status)) != status || interaction.ProbeStatusText(locale.English, status) != status {
			t.Errorf("筛选名称或英文状态发生变化：%q", status)
		}
	}
	if interaction.CanonicalProbeStatus(zh, "unknown-status") != "unknown-status" || interaction.ProbeStatusText(zh, "unknown-status") != "unknown-status" ||
		interaction.CanonicalProbeStatus(locale.English, "服务可用") != "服务可用" {
		t.Fatal("未知值或英文环境下的中文输入应保留原值")
	}
}

func TestProbeStatusNamesAreIndependent(t *testing.T) {
	statuses := interaction.ProbeStatuses()
	statuses[0] = "changed"
	if interaction.ProbeStatuses()[0] != "not probed" {
		t.Fatal("修改筛选候选不应改变其他界面的状态名")
	}
}
