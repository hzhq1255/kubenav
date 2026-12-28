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
	calls      []string
	endRequest func()
	status     string
}

func (r *batchReader) ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error) {
	r.calls = append(r.calls, id)
	if id == "a" {
		return kube.Result{}, ErrConfigChanged
	}
	if id == "c" {
		r.endRequest()
		return kube.Result{Status: r.status}, ctx.Err()
	}
	return kube.Result{Status: kube.Available}, nil
}

func TestBatchDeadlineDuringLastEntry(t *testing.T) {
	for _, status := range []string{"", kube.Available} {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		// 在最后一项请求或等待保存时，由调用方的截止时间终止本次操作。
		reader := &batchReader{endRequest: func() { <-ctx.Done() }, status: status}
		rows, err := Batch(ctx, reader, []model.Entry{{ID: "b"}, {ID: "c"}}, time.Second)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(reader.calls, []string{"b", "c"}) {
			t.Fatalf("最后一项超时未传回批次: calls=%v err=%v", reader.calls, err)
		}
		if len(rows) == 0 || rows[0].ID != "b" || rows[0].Err != nil {
			t.Fatal("超时前的结果丢失")
		}
		if status == "" {
			if len(rows) != 1 {
				t.Fatal("请求超时不应追加空响应")
			}
		} else if len(rows) != 2 || rows[1].ID != "c" || rows[1].Status != status || !errors.Is(rows[1].Err, context.DeadlineExceeded) {
			t.Fatal("保存超时应保留响应和超时错误")
		}
	}
}

func TestBatchKeepsCompletedResultsInOrder(t *testing.T) {
	targets := []model.Entry{{ID: "a"}, {ID: "b", Name: "second"}, {ID: "c"}, {ID: "d"}}
	for _, status := range []string{"", kube.Available} {
		ctx, cancel := context.WithCancel(t.Context())
		reader := &batchReader{endRequest: cancel, status: status}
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
