package probe

import (
	"context"
	"errors"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type EntryProber interface {
	ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error)
}

type BatchItem struct {
	ProbeResult
	Err error
}

// Batch 依次探测，单项错误不影响后续目标。调用方取消时返回已经完成的部分。
func Batch(ctx context.Context, reader EntryProber, targets []model.Entry, timeout time.Duration) ([]BatchItem, error) {
	rows := make([]BatchItem, 0, len(targets))
	for _, item := range targets {
		if err := ctx.Err(); err != nil {
			return rows, err
		}
		result, err := reader.ProbeEntry(ctx, item.ID, timeout)
		// 仅调用方取消或超时会中止批次；保存时终止仍保留完整响应。
		cause := ctx.Err()
		stopped := cause != nil && errors.Is(err, cause)
		if !stopped || result.Status != "" {
			rows = append(rows, BatchItem{
				ProbeResult: ProbeResult{ID: item.ID, Name: item.Name, Result: result},
				Err:         err,
			})
		}
		if stopped {
			return rows, err
		}
	}
	return rows, nil
}
