package console

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestBufferedPathLeavesConfirmationIntact(t *testing.T) {
	const input = "local\rny\n"
	in := bufio.NewReader(strings.NewReader(input))
	if _, err := in.Peek(len(input)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	keys := pathKeyReader{ctx: ctx, in: in, fd: -1}
	c := Console{In: in, Out: io.Discard}
	got, err := c.readLocalImportPath(ctx, bufio.NewReader(keys), keys.ready, "Path:", nil)
	if err != nil || got != "local" {
		t.Fatalf("path=%q err=%v", got, err)
	}
	cancel()
	if n, err := keys.Read(make([]byte, 1)); n != 0 || err != context.Canceled {
		t.Fatalf("取消后仍在读取：n=%d err=%v", n, err)
	}
	if line, err := in.ReadString('\n'); err != nil || line != "ny\n" {
		t.Fatalf("确认输入被改变：%q %v", line, err)
	}
}

func TestPathReadFailureRejectsPartialInput(t *testing.T) {
	var out bytes.Buffer
	c := Console{Out: &out, Lang: locale.English}
	in := bufio.NewReader(partialAnswer{errors.New("private read failure")})
	got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", nil)
	if got != "" || err == nil || err.Error() != "Cannot read the local path." || strings.Contains(out.String(), "private") {
		t.Fatalf("path=%q err=%v output=%q", got, err, out.String())
	}
}

func TestPathWriteFailureReturnsNoPath(t *testing.T) {
	failure := errors.New("output failed")
	for _, tc := range []struct {
		input, failOn string
		want          error
	}{
		{"a\r", "Tab complete path", io.ErrShortWrite},
		{"a\r", "Path:", failure},
		{"a\r", "> ", failure},
		{"a\r", "a", failure},
		{"a\r", "\r\n", failure},
		{pathPasteStart + "pasted" + pathPasteEnd + "\r", "pasted", failure},
	} {
		c := Console{Lang: locale.English, Out: pathTestWriter(func(p []byte) (int, error) {
			if tc.want == io.ErrShortWrite && strings.Contains(string(p), tc.failOn) {
				return len(p) - 1, nil
			}
			if string(p) == tc.failOn || (tc.failOn == "Path:" && strings.HasPrefix(string(p), "Path:")) {
				return 0, failure
			}
			return len(p), nil
		})}
		in := bufio.NewReader(strings.NewReader(tc.input))
		got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", nil)
		if got != "" || err != tc.want {
			t.Fatalf("failOn=%q path=%q err=%v", tc.failOn, got, err)
		}
	}
}

func TestPathPollFailureCancelsPendingScan(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	scanned := make(chan context.Context, 1)
	worker := presentation.NewPathCompleter(func(scan context.Context, value string) presentation.PathCompletion {
		scanned <- scan
		<-scan.Done()
		return presentation.PathCompletion{Value: value}
	})
	input := strings.NewReader("x\t")
	ready := func(int) (bool, error) {
		if input.Len() > 0 {
			return true, nil
		}
		return false, errors.New("private poll failure")
	}
	var out bytes.Buffer
	c := Console{Out: &out, Lang: locale.English}
	got, err := c.readLocalImportPath(ctx, bufio.NewReader(input), ready, "Path:", worker)
	if got != "" || err == nil || err.Error() != "Cannot read the local path." || strings.Contains(out.String(), "private") {
		t.Fatalf("path=%q err=%v output=%q", got, err, out.String())
	}
	if scan := awaitPathTest(t, scanned); scan.Err() != context.Canceled || ctx.Err() != nil {
		t.Fatalf("未丢弃扫描请求：scan=%v parent=%v", scan.Err(), ctx.Err())
	}
}

func TestPathCandidateWriteFailure(t *testing.T) {
	failure := errors.New("candidate output failed")
	worker := presentation.NewPathCompleter(func(_ context.Context, value string) presentation.PathCompletion {
		return presentation.PathCompletion{Value: value, Candidates: []string{"alpha", "another"}}
	})
	var out bytes.Buffer
	c := Console{Out: pathTestWriter(func(p []byte) (int, error) {
		if bytes.Contains(p, []byte("alpha")) {
			return 0, failure
		}
		return out.Write(p)
	})}
	script := pathInputScript{out: &out, deadline: time.Now().Add(3 * time.Second),
		steps: []pathInputStep{{"", "a\t"}, {"another", "\r"}}}
	got, err := c.readLocalImportPath(t.Context(), bufio.NewReader(&script), script.ready, "Path:", worker)
	if got != "" || err != failure || strings.Contains(out.String(), "another") {
		t.Fatalf("path=%q err=%v output=%q", got, err, out.String())
	}
}
