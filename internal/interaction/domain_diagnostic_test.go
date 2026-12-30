package interaction

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestDomainDiagnostics(t *testing.T) {
	for _, test := range []struct {
		cause error
		zh    string
	}{
		{model.Entry{}.Validate(), "条目 ID 或摘要无效"},
		{storage.ErrInvalidManifest, "配置库事务清单无效"},
		{storage.ErrTemporaryDirectory, "KUBECONFIG 临时目录无效"},
		{kube.ErrKeyConflict, "客户端私钥同时设置了路径和内联数据"},
	} {
		err := fmt.Errorf("private-marker: %w", test.cause)
		if got := ErrorText(locale.SimplifiedChinese, err, "operation failed"); !strings.Contains(got, test.zh) || strings.Contains(got, "private-marker") {
			t.Errorf("%v: %q", test.cause, got)
		}
		if got := ErrorText(locale.English, err, "operation failed"); got != test.cause.Error() {
			t.Errorf("English: %q", got)
		}
		if got := ErrorText(locale.English, errors.New(test.cause.Error()), "operation failed"); got != "operation failed" {
			t.Errorf("同文伪造错误被公开：%q", got)
		}
	}
}

func TestTranslationPreservesCause(t *testing.T) {
	cause := errors.New("private detail")
	err := PublicError(cause, "cannot probe this target")
	lang := locale.SimplifiedChinese
	if !errors.Is(err, cause) || ErrorText(lang, err, "operation failed") != lang.Text("cannot probe this target") {
		t.Fatal("翻译必须保留错误身份并隐藏底层详情")
	}
}

func TestTransactionFailureKeepsPrimaryOperation(t *testing.T) {
	private := errors.New("PRIVATE")
	for _, tc := range []struct {
		op   error
		want string
	}{
		{storage.ErrCommitUnknown, "无法确认配置库的提交结果。"},
		{storage.ErrStageConfig, "无法暂存现有配置。"},
		{storage.ErrInstallConfig, "无法安装暂存配置。"},
	} {
		err := errors.Join(fmt.Errorf("%w: %w", tc.op, private), ErrCancelled)
		got := PublicError(err, "operation failed")
		if Cancelled(got) || !errors.Is(got, private) || !errors.Is(got, ErrCancelled) ||
			ErrorText(locale.SimplifiedChinese, got, "operation failed") != tc.want {
			t.Fatalf("组合错误未保留主操作和原因链：%v", got)
		}
	}
}
