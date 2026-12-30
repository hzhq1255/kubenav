package probe

import (
	"context"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func (a Options) probeEntries(ctx context.Context, targets []model.Entry, timeout time.Duration, format output.Format) error {
	rows, err := interaction.CollectProbes(ctx, a.Observation, targets, timeout)
	if len(rows) == 0 {
		return err
	}
	return a.finishProbes(rows, format, len(targets) > 1)
}

func (a Options) finishProbes(rows []interaction.ProbeRow, format output.Format, batch bool) error {
	if format != output.Table {
		return a.writeMachineProbes(rows, format)
	}
	a.writeProbeResults(rows)
	for _, row := range rows {
		err := row.Err
		if err == nil {
			err = a.probeResultError(row.Result)
		}
		if err != nil {
			if batch {
				return errs.Wrap(err, "one or more checks did not succeed")
			}
			return err
		}
	}
	return nil
}

func (a Options) probeResultError(result kube.Result) error {
	reason := probe.FailureReason(result)
	if reason == "" {
		return nil
	}
	return errs.Newf("probe failed: %s", interaction.MessageKey(reason))
}
