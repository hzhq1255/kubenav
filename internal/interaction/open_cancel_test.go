package interaction

import (
	"context"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
)

type cancelledOpen struct {
	cancel   context.CancelFunc
	closeErr error
}

func (s cancelledOpen) ImportSources(importing.ImportSource) ([]importing.Source, error) {
	return []importing.Source{s}, nil
}

func (s cancelledOpen) Label() string { return "source" }

func (s cancelledOpen) Open(ctx context.Context) (importing.OpenSource, error) {
	s.cancel()
	return nil, errors.Join(ctx.Err(), s.closeErr)
}

func TestOpenCancellationKeepsCleanupCause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	failed := errors.New("private cleanup detail")
	_, problems, err := CollectImport(ctx, cancelledOpen{cancel, failed}, importing.ImportSource{}, model.Metadata{}, ImportSelection{})
	if len(problems) != 0 || !Cancelled(err) || !errors.Is(err, context.Canceled) || !errors.Is(err, failed) ||
		errs.Primary(CancellationError(err)) != ErrCancelled {
		t.Fatalf("打开来源时取消，应保留清理错误及取消状态：%v", err)
	}
}
