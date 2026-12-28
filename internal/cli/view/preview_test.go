package view

import (
	"errors"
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
		u, preview := NewPreview(out, locale.English)
		u.Heading("first")
		u.Heading("second")
		if err := preview.Check(); err == nil || err.Error() != "cannot display complete preview" || out.calls != 1 {
			t.Fatalf("err=%v calls=%d", err, out.calls)
		}
	}
}
