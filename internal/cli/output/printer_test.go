package output

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func TestPrinterIsolation(t *testing.T) {
	var diag bytes.Buffer
	out := &incompleteOutput{}
	o := New(out, &diag, locale.English)
	calls := 0
	err := Human(o.Result(), "Import", func(u view.UI, title string) {
		calls++
		u.Heading(title)
		u.Heading("second")
	})
	if !errors.Is(err, io.ErrShortWrite) || calls != 1 || out.calls != 1 {
		t.Fatalf("calls=%d writes=%d err=%v", calls, out.calls, err)
	}
	o.Message().Heading("report")
	if diag.String() != "report\n" {
		t.Fatal(diag.String())
	}
	if err := Machine(o, JSON, []protocol.Entry{}); !errors.Is(err, io.ErrShortWrite) || out.calls != 2 || calls != 1 {
		t.Fatalf("calls=%d writes=%d err=%v", calls, out.calls, err)
	}
}

func TestWriteFailureKeepsPrivateCause(t *testing.T) {
	cause := errors.New("private writer detail")
	o := New(&incompleteOutput{err: cause}, nil, locale.English)
	for _, err := range []error{o.Raw("answer\n"), Machine(o, JSON, []protocol.Entry{}), Machine(o, YAML, []protocol.Entry{})} {
		if !errors.Is(err, cause) || err.Error() != "cannot write command output" {
			t.Fatalf("err=%v", err)
		}
	}
}

func TestAlternativeMachinePrinter(t *testing.T) {
	entries := []protocol.Entry{{ID: "stable", Name: "Import", Tags: []string{"a"}}}
	out := &incompleteOutput{}
	calls := 0
	o := New(out, nil, locale.English).WithMachinePrinter(func(w io.Writer, value any, format protocol.Format) error {
		calls++
		got, ok := value.([]protocol.Entry)
		if !ok || len(got) != 1 || &got[0] != &entries[0] || format != protocol.YAML {
			t.Fatal("替代 Printer 未收到原公开投影")
		}
		// 即使替代 Printer 忽略 Write 的错误，也必须保留首错并停止写入。
		_, _ = io.WriteString(w, got[0].Name)
		_, _ = io.WriteString(w, "retry")
		return nil
	})
	if err := Machine(o, Table, entries); err == nil || calls != 0 {
		t.Fatal("非法格式调用了 Printer")
	}
	if err := Machine(o, YAML, entries); !errors.Is(err, io.ErrShortWrite) || calls != 1 || out.calls != 1 {
		t.Fatalf("err=%v calls=%d writes=%d", err, calls, out.calls)
	}
}
