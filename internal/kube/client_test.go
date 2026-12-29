package kube

import (
	"errors"
	"testing"
	"time"
)

func TestProbeAndNamespaceClientFailures(t *testing.T) {
	for _, tc := range []struct {
		name, want string
	}{
		{"missing context", Invalid},
		{"invalid CA", TLSError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse([]byte(testProbeConfig("https://127.0.0.1:1")))
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "missing context" {
				cfg.CurrentContext = "absent"
			} else {
				cfg.Clusters["test"].CertificateAuthorityData = []byte("invalid-test-ca")
			}
			got := NewProber().Probe(t.Context(), cfg, time.Second)
			if got.Status != tc.want || got.Identity != "" || len(got.ReviewAttempts) != 0 {
				t.Fatalf("客户端初始化失败后探测结果错误: %+v", got)
			}
			names, err := ListNamespaces(t.Context(), cfg, time.Second)
			var failure ListError
			if len(names) != 0 || !errors.As(err, &failure) || failure.Status != tc.want {
				t.Fatalf("命名空间错误分类与探测不一致: %v", err)
			}
		})
	}
}
