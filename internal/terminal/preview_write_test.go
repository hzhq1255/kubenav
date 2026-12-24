package terminal

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

type failPreviewAt struct {
	label  string
	failed bool
}

func (w *failPreviewAt) Write(p []byte) (int, error) {
	if !w.failed && bytes.Contains(p, []byte(w.label)) {
		w.failed = true
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestRepairRequiresCompletePreview(t *testing.T) {
	for _, label := range []string{"Original rescue path", repairQuestion} {
		t.Run(label, func(t *testing.T) {
			env, entry, candidate := repairCLIFixture(t)
			w := &failPreviewAt{label: label}
			input := strings.NewReader("y\n")
			code := Execute([]string{"repair", entry.ID, "--from", candidate}, input, io.Discard, w)
			if !w.failed || code != 1 || input.Len() != 2 {
				t.Fatalf("failed=%v exit=%d unread=%d", w.failed, code, input.Len())
			}
			assertRepairTestFile(t, env.store.Path(entry.ID), repairTestBroken)
			assertRepairTestNoRescue(t, env.store.Root)
		})
	}
}
