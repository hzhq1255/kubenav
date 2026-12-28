package probe

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type batchReader struct {
	calls  []string
	cancel context.CancelFunc
	status string
}

func (r *batchReader) ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error) {
	r.calls = append(r.calls, id)
	if id == "a" {
		return kube.Result{}, ErrConfigChanged
	}
	if id == "c" {
		r.cancel()
		return kube.Result{Status: r.status}, ctx.Err()
	}
	return kube.Result{Status: kube.Available}, nil
}

func TestBatchKeepsCompletedResultsInOrder(t *testing.T) {
	targets := []model.Entry{{ID: "a"}, {ID: "b", Name: "second"}, {ID: "c"}, {ID: "d"}}
	for _, status := range []string{"", kube.Available} {
		ctx, cancel := context.WithCancel(t.Context())
		reader := &batchReader{cancel: cancel, status: status}
		rows, err := Batch(ctx, reader, targets, time.Second)
		cancel()
		if !errors.Is(err, context.Canceled) || !slices.Equal(reader.calls, []string{"a", "b", "c"}) {
			t.Fatalf("取消后仍继续请求或丢失取消错误: %v, %v", reader.calls, err)
		}
		want := 2
		if status != "" {
			want++
		}
		if len(rows) != want || rows[0].ID != "a" || !errors.Is(rows[0].Err, ErrConfigChanged) ||
			rows[1].ID != "b" || rows[1].Name != "second" || rows[1].Status != kube.Available || rows[1].Err != nil {
			t.Fatalf("批次结果不完整或顺序改变: %+v", rows)
		}
		if status != "" && (rows[2].ID != "c" || rows[2].Status != status || !errors.Is(rows[2].Err, context.Canceled)) {
			t.Fatal("保存时取消应保留已完成的响应和取消错误")
		}
	}
}
