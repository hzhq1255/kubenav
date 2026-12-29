package presentation

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestSharedPathCompletionSlot(t *testing.T) {
	started, release := make(chan string, 2), make(chan struct{})
	worker := NewPathCompleter(func(_ context.Context, value string) PathCompletion {
		started <- value
		<-release
		return PathCompletion{Value: value}
	})
	first := worker.Start(t.Context(), "a", nil)
	defer close(release)
	if !first.Active() {
		t.Fatal("首次请求未启动")
	}
	if got := awaitPathTest(t, started); got != "a" {
		t.Fatalf("首次请求路径错误: %q", got)
	}
	first.Discard()
	if first.Active() {
		t.Fatal("取消后仍持有旧请求")
	}
	second := worker.Start(t.Context(), "b", nil)
	defer second.Discard()
	if second.Active() {
		t.Fatal("慢目录扫描尚未返回时不应并发扫描")
	}
}

func awaitPathTest[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for path input")
		var zero T
		return zero
	}
}

func TestLocalImportPathDiscardsLateResult(t *testing.T) {
	started, release := make(chan string, 2), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	woke := make(chan struct{}, 1)
	worker := NewPathCompleter(func(_ context.Context, value string) PathCompletion {
		started <- value
		<-release // 模拟不能由 context 中断的目录系统调用。
		return PathCompletion{Value: value + "-late"}
	})
	stale := worker.Start(t.Context(), "old", func() { woke <- struct{}{} })
	staleResult := stale.result
	if got := awaitPathTest(t, started); got != "old" {
		t.Fatal(got)
	}
	stale.Discard()
	for range 8 {
		if next := worker.Start(t.Context(), "new", nil); next.result != nil {
			next.Discard()
			t.Fatal("started a second scan while the canceled scan was still stuck")
		}
	}
	unblock()
	if result := awaitPathTest(t, staleResult); result.Value != "" || len(woke) != 0 {
		t.Fatalf("the stale result was published: %#v", result)
	}
	next := worker.Start(t.Context(), "fresh", nil)
	defer next.Discard()
	if result := awaitPathTest(t, next.result); result.Value != "fresh-late" {
		t.Fatalf("new scan not usable after the old one exits: %#v", result)
	}
}
