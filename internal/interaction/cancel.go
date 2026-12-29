package interaction

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
)

var ErrCancelled = errors.New("cancelled")

func SSHContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
