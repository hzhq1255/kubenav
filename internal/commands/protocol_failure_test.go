package commands

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

type firstWriteFault struct {
	failure error
	calls   int
}

func (w *firstWriteFault) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		return len(p) - 1, w.failure
	}
	return len(p), nil
}

// 专用协议沿用 v0.6.1 的退出约定，独立于普通机器输出。
func TestDedicatedProtocolWriteFailures(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	for _, tc := range []struct {
		command string
		writes  int
		onError int
	}{
		{"__command_metadata commands", len(newRoot(rootOptions{}).Commands()), 0},
		{"__complete", len(commandtest.Entries(t, env.Store)), 0},
		{"__kn_env select Alpha", 1, 1},
		{"ls --schema", 1, 1},
	} {
		for _, failure := range []error{nil, errors.New("private detail")} {
			var diag bytes.Buffer
			w := &firstWriteFault{failure: failure}
			want := 0
			if failure != nil {
				want = tc.onError
			}
			code := Execute(strings.Fields(tc.command), strings.NewReader(""), w, &diag)
			if code != want || w.calls != tc.writes || (diag.Len() == 0) != (want == 0) || strings.Contains(diag.String(), "private detail") {
				t.Errorf("%s short=%t: code=%d writes=%d diag=%q", tc.command, failure == nil, code, w.calls, diag.String())
			}
		}
	}
}
