package importing

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func checkFailure(t *testing.T, got, primary error, causes ...error) {
	t.Helper()
	if errs.Primary(got) != primary || !errors.Is(got, primary) || got.Error() != primary.Error() {
		t.Fatal("主错误或可见文本改变")
	}
	for i, cause := range causes {
		if !errors.Is(got, cause) {
			t.Errorf("丢失次要原因 %d", i)
		}
	}
}

func TestSSHForegroundFailure(t *testing.T) {
	restore := errors.New("synthetic-secret\x1b[31m")
	connect := errors.Join(errSSHConnection, errProxyStop)
	checkFailure(t, foregroundResult(connect, restore), errSSHForeground, errSSHConnection, errProxyStop, restore)
	if foregroundResult(connect, nil) != connect {
		t.Fatal("恢复成功时改变了建连结果")
	}
}

func TestSSHControlCleanupFailures(t *testing.T) {
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	c := sshControl{process: cmd.Process, done: make(chan struct{}), groupErr: errProxyStop, dir: t.TempDir() + "/synthetic-secret\x00"}
	close(c.done)
	err := c.Close()
	checkFailure(t, err, errControlRemove, errProxyStop)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Fatal("目录删除失败未保留底层路径错误")
	}
	if c.Close() != err {
		t.Fatal("重复关闭未复用首次结果")
	}
}

type failingRefreshSource struct {
	OpenSource
	openErr, readErr, closeErr error
	cancel                     context.CancelFunc
	closes                     int
}

func (*failingRefreshSource) Label() string { return "synthetic-secret" }

func (s *failingRefreshSource) Open(context.Context) (OpenSource, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return s, nil
}

func (s *failingRefreshSource) prepare(context.Context, []string, model.Metadata) ([]candidate, []ImportProblem) {
	return nil, []ImportProblem{{Source: s.Label(), Err: s.readErr}}
}

func (s *failingRefreshSource) Close() error {
	s.closes++
	if s.cancel != nil {
		s.cancel()
	}
	return s.closeErr
}

func TestRefreshConnectCancellation(t *testing.T) {
	// 只有建连子进程收到 Ctrl-C，父上下文仍可用，前台恢复成功。
	for _, cause := range []error{context.Canceled, errors.Join(context.Canceled, errProxyStop)} {
		s := &failingRefreshSource{openErr: foregroundResult(cause, nil)}
		plan, problems, err := new(importPlan).refreshSource(t.Context(), model.Entry{}, s)
		if plan != nil || problems != nil || s.closes != 0 || errs.Primary(err) != context.Canceled ||
			errors.Is(err, errProxyStop) != errors.Is(cause, errProxyStop) {
			t.Fatalf("建连取消应保留清理结果且不返回刷新计划或来源问题：%v", err)
		}
	}
}

func TestRefreshForegroundFailure(t *testing.T) {
	s := &failingRefreshSource{openErr: foregroundResult(context.Canceled, errSSHForeground)}
	plan, problems, err := new(importPlan).refreshSource(t.Context(), model.Entry{}, s)
	if err != nil || len(problems) != 1 || plan.HasChanges() || s.closes != 0 {
		t.Fatal("次要取消改变了打开失败的处理方式")
	}
	checkFailure(t, problems[0].Err, errSSHForeground, context.Canceled)
}

func TestRefreshReadFailures(t *testing.T) {
	for _, tc := range []struct {
		name              string
		cancel            bool
		closeErr, primary error
	}{
		{"cancel", true, nil, context.Canceled},
		{"close", false, errControlRemove, errControlRemove},
		{"both", true, errControlRemove, errControlRemove},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s := &failingRefreshSource{readErr: errors.New("token: synthetic-secret\x1b[31m"), closeErr: tc.closeErr}
			if tc.cancel {
				s.cancel = cancel
			}
			plan, problems, err := new(importPlan).refreshSource(ctx, model.Entry{}, s)
			if plan != nil || problems != nil || s.closes != 1 {
				t.Fatal("未关闭一次或泄露了未完成的计划")
			}
			checkFailure(t, err, tc.primary, s.readErr)
			if errors.Is(err, context.Canceled) != tc.cancel {
				t.Fatal("取消原因不符")
			}
		})
	}
}
