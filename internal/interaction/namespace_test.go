package interaction

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestNamespaceError(t *testing.T) {
	long := strings.Repeat("a", 64)
	for _, tc := range []struct{ name, template, zh string }{
		{"", "namespace must not be empty", "命名空间不能为空。"},
		{"a\"\n\x1b", "namespace %q must be lowercase alphanumeric or '-', starting and ending alphanumeric", `命名空间 "a\"\n\x1b" 只能含小写字母、数字或连字符，且首尾必须是字母或数字。`},
		{long, "namespace %q must be at most 63 characters", `命名空间 "` + long + `" 不能超过 63 个字符。`},
	} {
		cause := kube.ValidateNamespace(tc.name)
		wrapped := fmt.Errorf("private: %w", cause)
		got := NamespaceError(wrapped)
		if !errors.Is(got, wrapped) || got.Error() != cause.Error() {
			t.Errorf("unexpected error chain or English text: %v", got)
		}
		ds := errs.Diagnostics(got)
		if len(ds) != 1 || ds[0].Template() != tc.template {
			t.Fatalf("unexpected diagnostics: %v", ds)
		}
		args := ds[0].Args()
		if got := locale.SimplifiedChinese.Format(ds[0].Template(), args...); got != tc.zh {
			t.Errorf("中文诊断 = %q; want %q", got, tc.zh)
		}
		if tc.name == "" && len(args) != 0 || tc.name != "" && (len(args) != 1 || args[0] != tc.name) {
			t.Errorf("unexpected public arguments: %q", args)
		}
		safe := errs.Wrapf(wrapped, "safe %s", "message")
		for _, other := range []error{errors.New(cause.Error()), safe, fmt.Errorf("private: %w", safe), errors.Join(cause, safe)} {
			if NamespaceError(other) != other {
				t.Error("不应改写同文错误或已有公开诊断")
			}
		}
	}
}
