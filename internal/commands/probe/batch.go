package probe

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func (a Options) probeEntries(ctx context.Context, targets []model.Entry, timeout time.Duration, format protocol.Format) error {
	rows, err := interaction.CollectProbes(ctx, a.Lang, a.Observation, targets, timeout)
	if len(rows) == 0 {
		return err
	}
	return a.finishProbes(rows, format, len(targets) > 1)
}

func (a Options) finishProbes(rows []interaction.ProbeRow, format protocol.Format, batch bool) error {
	if format != cli.Table {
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
				return errors.New("one or more checks did not succeed")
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
	return fmt.Errorf(a.Lang.Text("probe failed: %s"), a.Lang.Text(reason))
}
