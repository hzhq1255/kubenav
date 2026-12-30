package interaction

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/kube"
)

// NamespaceError 只公开校验失败的名称，其他错误交回调用方按操作阶段处理。
func NamespaceError(err error) error {
	// 只沿单一原因链识别输入，不能越过已有诊断或从聚合错误中任选一项。
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if _, joined := cause.(interface{ Unwrap() []error }); joined || len(errs.Diagnostics(cause)) != 0 {
			return err
		}
	}
	var invalid kube.NamespaceError
	if !errors.As(err, &invalid) {
		return err
	}
	switch invalid.Reason {
	case kube.NamespaceEmpty:
		return errs.Wrap(err, "namespace must not be empty")
	case kube.NamespaceTooLong:
		return errs.Wrapf(err, "namespace %q must be at most 63 characters", invalid.Name)
	case kube.NamespaceInvalidLabel:
		return errs.Wrapf(err, "namespace %q must be lowercase alphanumeric or '-', starting and ending alphanumeric", invalid.Name)
	}
	return err
}
