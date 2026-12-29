package interaction

import (
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type noticeDirectory struct{ err error }

func (noticeDirectory) ConfigPath(id string) string { return "/library/" + id }
func (d noticeDirectory) Entries() ([]model.Entry, error) {
	return []model.Entry{{ID: "previous"}}, d.err
}

type alwaysOverridden struct{}

func (alwaysOverridden) OverridesDefault(string, string, kube.RelativeReferences) bool { return true }

func TestSwitchNoticeReadOnlyDirectory(t *testing.T) {
	t.Setenv("KUBECONFIG", "/library/previous")
	for _, err := range []error{nil, errors.New("unavailable")} {
		text := SwitchNotice(locale.English, false, noticeDirectory{err}, alwaysOverridden{}, "next", kube.NoRelativeReferences)
		if !strings.Contains(text, "KUBECONFIG") || strings.Contains(text, "--unset") != (err == nil) {
			t.Fatalf("读取错误 %v 时的覆盖提示：%q", err, text)
		}
	}
}
