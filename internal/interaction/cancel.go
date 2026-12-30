package interaction

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/common/errs"
)

var ErrCancelled = errors.New("cancelled")

// CancellationError 在已确认取消的入口保留原始原因和次要清理错误。
func CancellationError(err error) error {
	if errs.Primary(err) == context.Canceled {
		return errors.Join(ErrCancelled, err)
	}
	return err
}

func SSHContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
