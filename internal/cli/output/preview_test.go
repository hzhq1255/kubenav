package output

import (
	"errors"
	"io"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type incompleteOutput struct {
	calls int
	err   error
}

func (w *incompleteOutput) Write(p []byte) (int, error) {
	w.calls++
	return len(p) - 1, w.err
}

func TestPreviewStopsAtFirstWriteFailure(t *testing.T) {
	for _, failure := range []error{nil, errors.New("private detail")} {
		out := &incompleteOutput{err: failure}
		u := New(nil, out, locale.English).Message()
		u.Heading("first")
		u.Heading("second")
		cause := failure
		if cause == nil {
			cause = io.ErrShortWrite
		}
		if err := u.CheckPreview(); !errors.Is(err, cause) || err.Error() != "cannot display complete preview" || out.calls != 1 {
			t.Fatalf("err=%v calls=%d", err, out.calls)
		}
	}
}
