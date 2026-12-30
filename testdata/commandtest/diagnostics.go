package commandtest

import (
	"context"
	"errors"
	"fmt"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

// 同一组真实调用和伪造错误分别经过 CLI 诊断流与全屏任务。
type DiagnosticCase struct {
	Err  error
	Want string
}

func DiagnosticCases(ctx context.Context) []DiagnosticCase {
	private := errors.New("users: [{token: synthetic-private}]\n\x1b[31m")
	_, _, closeFailure := interaction.CollectImport(ctx, failedClose{closeErr: private}, importing.ImportSource{}, model.Metadata{},
		interaction.ImportSelection{Choose: func(string, []importing.SourceContext) ([]string, error) {
			return nil, interaction.ErrCancelled
		}})
	return []DiagnosticCase{
		{private, "operation failed"},
		{errors.New(environment.ErrEntryMissing.Error()), "operation failed"},
		{fmt.Errorf("synthetic-private: %w", environment.ErrEntryMissing), "selected entry no longer exists"},
		{errs.Wrap(errs.Wrap(private, "cannot probe this target"), "could not save probe history"), "could not save probe history"},
		{closeFailure, "operation cancelled; could not close the source"},
	}
}

type failedClose struct {
	importing.OpenSource
	closeErr error
}

func (f failedClose) ImportSources(importing.ImportSource) ([]importing.Source, error) {
	return []importing.Source{f}, nil
}
func (f failedClose) Label() string                                      { return "source" }
func (f failedClose) Open(context.Context) (importing.OpenSource, error) { return f, nil }
func (f failedClose) Contexts() []importing.SourceContext {
	return []importing.SourceContext{{Name: "one"}, {Name: "two"}}
}
func (f failedClose) Close() error { return f.closeErr }
