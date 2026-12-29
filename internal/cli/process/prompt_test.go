package process

import (
	"io"
	"os"
	"runtime"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func readShellMask(t *testing.T) shellSignalMask {
	t.Helper()
	var mask shellSignalMask
	if err := shellThreadMask(shellBlock, nil, &mask); err != nil {
		t.Fatal(err)
	}
	return mask
}

type maskRecorder struct {
	mask shellSignalMask
	err  error
	fail bool
}

func (w *maskRecorder) Write(p []byte) (int, error) {
	w.err = shellThreadMask(shellBlock, nil, &w.mask)
	if w.fail {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestShellPromptThreadMask(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	original := readShellMask(t)
	defer func() {
		if err := shellThreadMask(shellSetMask, &original, nil); err != nil {
			t.Fatal(err)
		}
	}()
	var signal shellSignalMask
	signal.blockTTOU()
	if err := shellThreadMask(shellUnblock, &signal, nil); err != nil {
		t.Fatal(err)
	}
	unblocked := readShellMask(t)
	blocked := unblocked
	blocked.blockTTOU()
	for _, before := range []shellSignalMask{unblocked, blocked} {
		if err := shellThreadMask(shellSetMask, &before, nil); err != nil || readShellMask(t) != before {
			t.Fatalf("设置线程掩码失败：%v", err)
		}
		for _, fail := range []bool{false, true} {
			w := &maskRecorder{fail: fail}
			a := Launcher{ErrOut: w}
			a.writeShellPrompt(func(u view.UI) { u.Note("test", presentation.Plain) })
			if w.err != nil || w.mask != blocked {
				t.Errorf("写入时未单独屏蔽 SIGTTOU：%v %v", w.mask, w.err)
			}
			if got := readShellMask(t); got != before {
				t.Fatalf("写入后线程掩码未恢复：%v，预期 %v", got, before)
			}
		}
	}
}

func TestShellPromptSkipsUnknownTerminalState(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	a := Launcher{Terminal: true, ErrOut: w}
	if a.interactiveShell("session") {
		t.Error("无法确认前台进程组时启用了会话提示")
	}
	// 即使启动时允许提示，写入前已无法读取终端状态也应跳过。
	a.writeShellPrompt(func(u view.UI) { u.Note("unexpected", presentation.Plain) })
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || len(got) != 0 {
		t.Fatalf("终端状态未知时写入了提示：%q %v", got, err)
	}
}
