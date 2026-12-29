package interaction

import (
	"context"
	"errors"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/probe"
)

const DefaultProbeTimeout = 5 * time.Second

var ErrProbeTargets = errors.New("cannot read probe targets")

func CollectProbes(ctx context.Context, lang locale.Language, observation probe.EntryProber, targets []model.Entry, timeout time.Duration) ([]ProbeRow, error) {
	results, err := probe.Batch(ctx, observation, targets, timeout)
	rows := make([]ProbeRow, len(results))
	for i, item := range results {
		rows[i] = NewProbeRow(lang, item.Name, item.ID, item.Result, item.Err)
	}
	return rows, err
}
