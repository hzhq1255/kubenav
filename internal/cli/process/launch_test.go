package process

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type sessionRecorder struct {
	target  activation.SwitchTarget
	pid     int
	closed  []activation.SessionCopy
	failure error
}

func (r *sessionRecorder) Open(scope string, target activation.SwitchTarget, ns string) (activation.SessionCopy, error) {
	if scope != "run" || target != r.target || ns != "team" {
		return activation.SessionCopy{}, errors.New("unexpected session request")
	}
	var copy activation.SessionCopy
	copy.ID, copy.Path = "session-id", "/synthetic/path with spaces"
	return copy, nil
}

func (r *sessionRecorder) Attach(copy activation.SessionCopy, pid int) error {
	if copy.ID != "session-id" || copy.Owner != 0 || pid <= 0 {
		return errors.New("unexpected attachment")
	}
	r.pid = pid
	return nil
}

func (r *sessionRecorder) Close(copy activation.SessionCopy) error {
	r.closed = append(r.closed, copy)
	return r.failure
}

func TestLaunchCleanupPreservesChildFailure(t *testing.T) {
	for _, exit := range []string{"0", "23"} {
		r := &sessionRecorder{target: activation.ViewedTarget("id", "dev", "digest"), failure: errors.New("cleanup")}
		var out, diag bytes.Buffer
		l := Launcher{Runtime: r, In: strings.NewReader("data\n"), Out: &out, ErrOut: &diag, Lang: locale.English}
		err := l.Launch("run", r.target, "team", []string{"/bin/sh", "-c", `read line; printf '%s:%s:%s' "$line" "$KUBENAV_SESSION" "$KUBECONFIG"; exit ` + exit})
		if len(r.closed) != 1 || r.pid <= 0 || r.closed[0].Owner != r.pid || r.closed[0].ID != "session-id" {
			t.Fatalf("回收副本与子进程不符：%+v", r)
		}
		if out.String() != "data:session-id:/synthetic/path with spaces" {
			t.Fatalf("输入或环境变量未传递：%q", out.String())
		}
		if exit == "0" {
			if !errors.Is(err, r.failure) || diag.Len() != 0 {
				t.Fatalf("清理错误：%v %q", err, diag.String())
			}
		} else if !errors.Is(err, Status(23)) || !errors.Is(err, r.failure) || diag.String() != "Session cleanup failed\n" {
			t.Fatalf("子进程退出状态丢失：%v %q", err, diag.String())
		}
	}
}
