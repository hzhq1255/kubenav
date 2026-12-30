package commands

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

type shortHelp struct{ calls int }

func (w *shortHelp) Write(p []byte) (int, error) {
	w.calls++
	return len(p) - 1, nil
}

func TestHelpFailureIsLocalToDispatch(t *testing.T) {
	commandtest.Isolate(t)
	for _, args := range [][]string{{"--help"}, {"ls", "--help"}} {
		var w shortHelp
		var out, diag bytes.Buffer
		lang, err := run(args, strings.NewReader(""), &w, &diag)
		if !errors.Is(err, io.ErrShortWrite) || w.calls != 1 {
			t.Fatalf("%v: 首次写错未传回，err=%v calls=%d", args, err, w.calls)
		}
		if code := exitCode(&diag, lang, err); code != 0 || diag.Len() != 0 {
			t.Fatalf("帮助退出契约改变：%d %q", code, diag.String())
		}
		if _, err := run(args, strings.NewReader(""), &out, &diag); err != nil || out.Len() == 0 {
			t.Fatalf("后续派发受影响：%v", err)
		}
	}
}
