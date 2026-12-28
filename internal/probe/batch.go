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
		// 网络请求中途取消没有结果；等待保存时取消仍有完整响应。
		cancelled := errors.Is(err, context.Canceled) && ctx.Err() != nil
		if !cancelled || result.Status != "" {
			rows = append(rows, BatchItem{
				ProbeResult: ProbeResult{ID: item.ID, Name: item.Name, Result: result},
				Err:         err,
			})
		}
		if cancelled {
			return rows, err
		}
	}
	return rows, nil
}
