package protocol_test

import (
	"testing"

	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func TestProjectProbePreservesAttemptOrderAndMissingStatus(t *testing.T) {
	result := kube.Result{Status: kube.Available, ReviewAttempts: []kube.ReviewAttempt{
		{Version: "v1", HTTPStatus: 404},
		{Version: "v1beta1"},
		{Version: "v1alpha1", HTTPStatus: 403},
	}}
	item := protocol.ProjectProbe("external", "", result)
	attempts := item.Authentication.Attempts
	if item.ID != nil || len(attempts) != 3 {
		t.Fatalf("外部配置不应有受管 ID，且应保留全部尝试：%+v", item)
	}
	for i, want := range result.ReviewAttempts {
		got := attempts[i]
		if got.APIVersion != want.Version || (got.HTTPStatus == nil) != (want.HTTPStatus == 0) ||
			got.HTTPStatus != nil && *got.HTTPStatus != want.HTTPStatus {
			t.Errorf("第 %d 次尝试：got %+v want %+v", i+1, got, want)
		}
	}
}
