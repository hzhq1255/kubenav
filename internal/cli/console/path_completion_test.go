package console

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
	"golang.org/x/sys/unix"
)

func awaitPathTest[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for path input")
		var zero T
		return zero
	}
}

func TestCLIImportPathCancelDuringLookup(t *testing.T) {
	for _, kind := range []string{"Ctrl+C", "signal", "Enter"} {
		t.Run(kind, func(t *testing.T) {
			input, keys, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer input.Close()
			defer keys.Close()
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			started, release := make(chan string, 1), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			worker := completion.NewPathCompleter(func(_ context.Context, value string) completion.PathCompletion {
				started <- value
				<-release
				return completion.PathCompletion{Value: value + "-wrong"}
			})
			var transcript bytes.Buffer
			in := pathKeyReader{ctx, bufio.NewReader(input), input, int(input.Fd())}
			type response struct {
				value string
				err   error
			}
			done := make(chan response, 1)
			go func() {
				c := Console{Out: &transcript}
				value, err := c.readLocalImportPath(ctx, bufio.NewReader(in), in.ready, "Path:", worker)
				done <- response{value, err}
			}()
			if _, err := io.WriteString(keys, "local\t"); err != nil {
				t.Fatal(err)
			}
			if got := awaitPathTest(t, started); got != "local" {
				t.Fatal(got)
			}
			switch kind {
			case "signal":
				stop()
			case "Ctrl+C", "Enter":
				key := "\x03"
				if kind == "Enter" {
					key = "\r"
				}
				if _, err := io.WriteString(keys, key); err != nil {
					t.Fatal(err)
				}
			}
			got := awaitPathTest(t, done)
			if kind == "Enter" {
				if got.err != nil || got.value != "local" {
					t.Fatalf("Enter waited for or used the unfinished result: %#v", got)
				}
			} else if !errors.Is(got.err, interaction.ErrCancelled) || got.value != "" {
				t.Fatalf("did not cancel before enumeration finished: %#v", got)
			}
			if strings.Contains(transcript.String(), "-wrong") {
				t.Fatal("showed an obsolete result")
			}
		})
	}
}

func TestCLIImportPathBlockedOutputCancels(t *testing.T) {
	var fd [2]int
	if err := unix.Pipe(fd[:]); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd[0])
	defer unix.Close(fd[1])
	if err := unix.SetNonblock(fd[1], true); err != nil {
		t.Fatal(err)
	}
	fill := make([]byte, 8192)
	for {
		_, err := unix.Write(fd[1], fill)
		if errors.Is(err, unix.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, done := make(chan struct{}), make(chan error, 1)
	firstCheck := sync.OnceFunc(func() { close(started) })
	go func() {
		out := pathTerminalOutput{fd[1], func() error { firstCheck(); return ctx.Err() }}
		_, err := io.WriteString(out, "candidate")
		done <- err
	}()
	awaitPathTest(t, started)
	cancel()
	if err := awaitPathTest(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("blocked output did not preserve cancellation: %v", err)
	}
}

func TestCLIImportPathRechecksCancellationOnEnter(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out bytes.Buffer
	c := Console{Out: pathTestWriter(func(p []byte) (int, error) {
		if string(p) == "\r\n" && strings.HasSuffix(out.String(), "> local") {
			cancel()
		}
		return out.Write(p)
	})}
	in := bufio.NewReader(strings.NewReader("local\r"))
	got, err := c.readLocalImportPath(ctx, in, func(int) (bool, error) { return true, nil }, "Path:", completion.LocalPathCompleter())
	if got != "" || !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("path crossed the cancellation boundary: %q %v", got, err)
	}
}

func TestCLIImportPathDoesNotReadConfirmation(t *testing.T) {
	input, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer keys.Close()
	output, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	defer writer.Close()
	if _, err := io.WriteString(keys, "local\rny\n"); err != nil {
		t.Fatal(err)
	}
	if err := keys.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	c := Console{In: bufio.NewReader(input), Out: writer}
	got, err := c.readLocalImportTerminal(ctx, input, int(writer.Fd()), "Path:")
	if got != "local" || err != nil {
		t.Fatalf("local path=%q err=%v", got, err)
	}
	if err := c.Confirm("Write?"); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("confirmation must read ny, not y: %v", err)
	}
}

type pathTestWriter func([]byte) (int, error)

func (w pathTestWriter) Write(p []byte) (int, error) { return w(p) }

func TestCLIImportPathBracketedPaste(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if enable, disable := pathPasteMode("xterm-256color"); enable != "\x1b[?2004h" || disable != "\x1b[?2004l" {
		t.Fatalf("suitable NO_COLOR terminal lacks a paired paste mode: %q / %q", enable, disable)
	}
	if enable, disable := pathPasteMode("dumb"); enable != "" || disable != "" {
		t.Fatalf("dumb terminal must not switch paste mode: %q / %q", enable, disable)
	}
	for _, tt := range []struct {
		name, payload, want string
	}{
		{"safe", "团队/单行 文件.yaml", "./团队/单行 文件.yaml"},
		{"multiline", "bad\r\ny\r\n", "./"},
		{"controls", "bad\t\x1b[31m\u202e", "./"},
		{"paste-with-cancel-key", "bad\x03", "./"},
		{"oversize", strings.Repeat("a", 8192), "./"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			c := Console{Out: &out}
			in := bufio.NewReader(strings.NewReader("./\x1b[200~" + tt.payload + "\x1b[201~\rnext\n"))
			got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", completion.LocalPathCompleter())
			next, _ := in.ReadString('\n')
			if got != tt.want || err != nil || next != "next\n" || strings.Contains(out.String(), "\x1b") {
				t.Fatalf("value starts %.60q (%d bytes) err=%v next=%q transcript bytes=%d", got, len(got), err, next, out.Len())
			}
		})
	}
	c := Console{Out: io.Discard}
	in := bufio.NewReader(strings.NewReader("local\x1b[200~partial\nyes\n"))
	if got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", completion.LocalPathCompleter()); got != "" || !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("unterminated paste must cancel: %q %v", got, err)
	}
}

func TestCLIImportPathEditing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	for _, file := range []string{"入口 A/二层/配置 文件.yaml", "入口 B/ignore"} {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ready := func(int) (bool, error) { return true, nil }
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				var out bytes.Buffer
				c := Console{Out: tableOutput{&out, width}, Lang: lang}
				script := pathInputScript{out: &out, deadline: time.Now().Add(3 * time.Second), steps: []pathInputStep{
					{"", "不存在/\t"},
					{presentation.Bilingual(lang, "Cannot list this local directory.", "无法列出此本地目录。"), "\x15./入\t"},
					{`"入口 B/"`, "A\t"},
					{"> ./入口 A/", "二\t"},
					{"> ./入口 A/二层/", "配\t"},
					{"> ./入口 A/二层/配置 文件.yaml", "\rnext\n"},
				}}
				in := bufio.NewReader(&script)
				value, err := c.readLocalImportPath(t.Context(), in, script.ready, lang.Text("Local kubeconfig path (empty to cancel): "), completion.LocalPathCompleter())
				if value != "./入口 A/二层/配置 文件.yaml" || err != nil {
					t.Fatalf("path=%q err=%v\n%s", value, err, &out)
				}
				if next, _ := in.ReadString('\n'); next != "next\n" {
					t.Fatalf("read beyond Enter: %q", next)
				}
				for _, want := range []string{
					presentation.Bilingual(lang, "Tab complete path", "Tab 补全路径"),
					presentation.Bilingual(lang, "Cannot list this local directory.", "无法列出此本地目录。"),
					`"入口 A/"`, `"入口 B/"`,
				} {
					if !strings.Contains(out.String(), want) {
						t.Errorf("missing %q:\n%s", want, &out)
					}
				}
				for _, line := range strings.Split(out.String(), "\r\n") {
					if strings.Contains(line, "\x1b") || render.Width(line) > width {
						t.Errorf("unexpected control sequence or wide line: %q", line)
					}
				}
			})
		}
	}
	for _, input := range []string{"", "\x03", "\x04", "\x1b", "入口\t\x03"} {
		c := Console{Out: io.Discard}
		// 取消后扫描可能仍在收尾，避免与共享扫描器替换测试并发访问。
		worker := completion.NewPathCompleter(completion.ScanLocalPath)
		_, err := c.readLocalImportPath(t.Context(), bufio.NewReader(strings.NewReader(input)), ready, "Path:", worker)
		if !errors.Is(err, interaction.ErrCancelled) {
			t.Errorf("input %q: %v", input, err)
		}
	}
	var out bytes.Buffer
	c := Console{Out: &out}
	in := bufio.NewReader(strings.NewReader("./a\u0301\b\x1b[D入口\u202e \r"))
	got, err := c.readLocalImportPath(t.Context(), in, ready, "Path:", completion.LocalPathCompleter())
	if got != "./入口 " || err != nil || strings.ContainsAny(out.String(), "\x1b\u202e") {
		t.Fatalf("terminal chars leaked or editing failed: %q %v\n%s", got, err, &out)
	}
}

type pathInputStep struct{ after, text string }

type pathInputScript struct {
	out      *bytes.Buffer
	steps    []pathInputStep
	deadline time.Time
}

func (s *pathInputScript) ready(_ int) (bool, error) {
	if len(s.steps) == 0 || strings.Contains(s.out.String(), s.steps[0].after) {
		return true, nil
	}
	if time.Now().After(s.deadline) {
		return false, context.DeadlineExceeded
	}
	return false, nil
}

func (s *pathInputScript) Read(p []byte) (int, error) {
	if len(s.steps) == 0 {
		return 0, io.EOF
	}
	n := copy(p, s.steps[0].text)
	s.steps[0].text = s.steps[0].text[n:]
	if s.steps[0].text == "" {
		s.steps = s.steps[1:]
	}
	return n, nil
}

func TestCLIUsesSharedLocalImportPathSlot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// 串行替换扫描器，保留两个生产入口各自获取补全器的路径。
	shared := completion.LocalPathCompleter()
	original := *shared
	defer func() { *shared = original }()
	started, release, finished := make(chan string, 1), make(chan struct{}), make(chan struct{})
	*shared = *completion.NewPathCompleter(func(_ context.Context, value string) completion.PathCompletion {
		started <- value
		<-release
		return completion.PathCompletion{Value: value}
	})
	request := shared.Start(t.Context(), "slow", func() { close(finished) })
	defer request.Discard()
	defer func() {
		close(release)
		awaitPathTest(t, finished)
	}()
	if got := awaitPathTest(t, started); got != "slow" {
		t.Fatalf("扫描路径错误: %q", got)
	}

	const busy = "A directory lookup is still running."
	input, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer keys.Close()
	if _, err := io.WriteString(keys, "local\t\r"); err != nil {
		t.Fatal(err)
	}
	output, err := os.CreateTemp(home, "transcript-")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	c := Console{In: bufio.NewReader(input), Lang: locale.English}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if got, err := c.readLocalImportTerminal(ctx, input, int(output.Fd()), "Path:"); err != nil || got != "local" {
		t.Fatalf("CLI 输入被改变: %q, %v", got, err)
	}
	if data, err := os.ReadFile(output.Name()); err != nil || !bytes.Contains(data, []byte(busy)) {
		t.Fatalf("CLI 未报告扫描占用: %q, %v", data, err)
	}

}

type tableOutput struct {
	io.Writer
	width int
}

func (w tableOutput) TerminalWidth() int { return w.width }
