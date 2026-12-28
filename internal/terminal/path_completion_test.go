package terminal

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"golang.org/x/sys/unix"
)

func TestCompleteLocalImportPath(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	for _, path := range []string{
		"项目 A/二层/配置 文件.yaml", "项目 B/other", "项目 A/二层/有空格 ",
		"tree/child/.keep", "tree/分支.yaml", "错误候选\x1b[31m", "错误候选\u202e",
		"前缀甲", "前缀乙", ".隐藏", "资料[red].yaml",
	} {
		put(t, filepath.Join(env.home, path), "此测试不需要合法 kubeconfig")
	}
	if err := os.Symlink("tree/child", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input, value string
		candidates   []string
		unavailable  bool
	}{
		{"", "", []string{"link/", "tree/", "前缀乙", "前缀甲", "资料[red].yaml", "项目 A/", "项目 B/"}, false},
		{"项", "项目 ", []string{"项目 A/", "项目 B/"}, false},
		{"前缀", "前缀", []string{"前缀乙", "前缀甲"}, false},
		{"./项目 A", "./项目 A/", nil, false},
		{"项目 A/二", "项目 A/二层/", nil, false},
		{"项目 A/二层/配", "项目 A/二层/配置 文件.yaml", nil, false},
		{"项目 A/二层/有", "项目 A/二层/有空格 ", nil, false},
		{"~/项目 A/二", "~/项目 A/二层/", nil, false},
		{"~", "~/", nil, false},
		{env.home + "/项目 B/o", env.home + "/项目 B/other", nil, false},
		{"link", "link/", nil, false},
		{"./link//../分", "./link//../分支.yaml", nil, false},
		{".隐", ".隐藏", nil, false},
		{"错误候选", "错误候选", nil, false},
		{"不存在/", "不存在/", nil, true},
		{"项目 A/二层/配置 文件.yaml/", "项目 A/二层/配置 文件.yaml/", nil, true},
		{"\x1b", "\x1b", nil, true},
	} {
		got := presentation.ScanLocalPath(t.Context(), tt.input)
		if got.Value != tt.value || !slices.Equal(got.Candidates, tt.candidates) || got.Unavailable != tt.unavailable {
			t.Errorf("complete %q = %#v, want %q, %q, unavailable=%t", tt.input, got, tt.value, tt.candidates, tt.unavailable)
		}
	}
	// 两个长文件名末段不同，窄屏折行不截断或合并任何字素。
	name := strings.Repeat("宽 e\u0301 ", 20) + "区分.yaml "
	lines := presentation.PathCandidateLines(name, 60)
	var got strings.Builder
	for _, line := range lines {
		if render.Width(line) > 60 {
			t.Errorf("too wide: %q", line)
		}
		got.WriteString(strings.TrimPrefix(line, presentation.Indent))
	}
	if got.String() != `"`+name+`"` || len(lines) < 2 {
		t.Fatalf("path wrap changed filename: %q", got.String())
	}
}

func TestCompleteLocalImportPathTilde(t *testing.T) {
	env := isolate(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	put(t, filepath.Join(env.home, "home.yaml"), "")
	put(t, filepath.Join(cwd, "~", "local.yaml"), "")

	check := func(input, value string, candidates ...string) {
		t.Helper()
		got := presentation.ScanLocalPath(t.Context(), input)
		if got.Value != value || !slices.Equal(got.Candidates, candidates) || got.Unavailable {
			t.Errorf("complete %q = %#v, want %q and %q", input, got, value, candidates)
		}
	}
	check("", "")
	check("~", "~/")
	check("~/", "~/home.yaml")
	check("./~", "./~/")
	check("./~/", "./~/local.yaml")

	put(t, filepath.Join(cwd, "~alpha"), "")
	check("", "~alpha")
	put(t, filepath.Join(cwd, "~beta"), "")
	check("", "", "~alpha", "~beta")
	check("~a", "~alpha")
	check("./~", "./~", "~/", "~alpha", "~beta")
}

func TestLocalImportPathCandidateLimit(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	for i := range 50 {
		put(t, fmt.Sprintf("配置 alpha %02d.yaml", i), "")
	}
	put(t, "配置 beta.yaml", "")
	got := presentation.ScanLocalPath(t.Context(), "配")
	if len(got.Candidates) < 2 || len(got.Candidates) >= 50 || got.Value != "配置 " ||
		!strings.Contains(got.Feedback(locale.English, "配").Text, "Some matches are not shown") {
		t.Fatalf("want bounded matches, truncation notice and a prefix considering the omitted match; got %#v", got)
	}
}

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
			worker := presentation.NewPathCompleter(func(_ context.Context, value string) presentation.PathCompletion {
				started <- value
				<-release
				return presentation.PathCompletion{Value: value + "-wrong"}
			})
			var transcript bytes.Buffer
			in := pathKeyReader{ctx, bufio.NewReader(input), input, int(input.Fd())}
			type response struct {
				value string
				err   error
			}
			done := make(chan response, 1)
			go func() {
				c := console{out: &transcript}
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
	c := console{out: pathTestWriter(func(p []byte) (int, error) {
		if string(p) == "\r\n" && strings.HasSuffix(out.String(), "> local") {
			cancel()
		}
		return out.Write(p)
	})}
	in := bufio.NewReader(strings.NewReader("local\r"))
	got, err := c.readLocalImportPath(ctx, in, func(int) (bool, error) { return true, nil }, "Path:", presentation.LocalPathCompleter())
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
	c := console{in: bufio.NewReader(input), out: writer}
	got, err := c.readLocalImportTerminal(ctx, input, int(writer.Fd()), "Path:")
	if got != "local" || err != nil {
		t.Fatalf("local path=%q err=%v", got, err)
	}
	if err := c.confirm("Write?"); !errors.Is(err, interaction.ErrCancelled) {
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
			c := console{out: &out}
			in := bufio.NewReader(strings.NewReader("./\x1b[200~" + tt.payload + "\x1b[201~\rnext\n"))
			got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", presentation.LocalPathCompleter())
			next, _ := in.ReadString('\n')
			if got != tt.want || err != nil || next != "next\n" || strings.Contains(out.String(), "\x1b") {
				t.Fatalf("value starts %.60q (%d bytes) err=%v next=%q transcript bytes=%d", got, len(got), err, next, out.Len())
			}
		})
	}
	c := console{out: io.Discard}
	in := bufio.NewReader(strings.NewReader("local\x1b[200~partial\nyes\n"))
	if got, err := c.readLocalImportPath(t.Context(), in, func(int) (bool, error) { return true, nil }, "Path:", presentation.LocalPathCompleter()); got != "" || !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("unterminated paste must cancel: %q %v", got, err)
	}
}

func TestCLIImportPathEditing(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	put(t, "入口 A/二层/配置 文件.yaml", "")
	put(t, "入口 B/ignore", "")
	ready := func(int) (bool, error) { return true, nil }
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				var out bytes.Buffer
				c := console{out: tableOutput{&out, width}, lang: lang}
				script := pathInputScript{out: &out, deadline: time.Now().Add(3 * time.Second), steps: []pathInputStep{
					{"", "不存在/\t"},
					{presentation.Bilingual(lang, "Cannot list this local directory.", "无法列出此本地目录。"), "\x15./入\t"},
					{`"入口 B/"`, "A\t"},
					{"> ./入口 A/", "二\t"},
					{"> ./入口 A/二层/", "配\t"},
					{"> ./入口 A/二层/配置 文件.yaml", "\rnext\n"},
				}}
				in := bufio.NewReader(&script)
				value, err := c.readLocalImportPath(t.Context(), in, script.ready, lang.Text("Local kubeconfig path (empty to cancel): "), presentation.LocalPathCompleter())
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
		c := console{out: io.Discard}
		_, err := c.readLocalImportPath(t.Context(), bufio.NewReader(strings.NewReader(input)), ready, "Path:", presentation.LocalPathCompleter())
		if !errors.Is(err, interaction.ErrCancelled) {
			t.Errorf("input %q: %v", input, err)
		}
	}
	var out bytes.Buffer
	c := console{out: &out}
	in := bufio.NewReader(strings.NewReader("./a\u0301\b\x1b[D入口\u202e \r"))
	got, err := c.readLocalImportPath(t.Context(), in, ready, "Path:", presentation.LocalPathCompleter())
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

func TestCLIImportPathNonTTY(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("NO_COLOR", "")
	put(t, "团队 dir/本地 文件.yaml", config("https://local.invalid", "synthetic"))
	for _, term := range []string{"xterm-256color", "dumb"} {
		t.Setenv("TERM", term)
		var out, stderr bytes.Buffer
		args := []string{"import", "--no-edit", "--all-contexts"}
		if code := Execute(args, strings.NewReader("1\n团队 dir/本\t\n"), &out, &stderr); code != 1 {
			t.Fatalf("typed Tab triggered completion: code=%d stderr=%s", code, &stderr)
		}
		if code := Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\nn\n"), &out, &stderr); code != 2 {
			t.Fatalf("cancel: code=%d stderr=%s", code, &stderr)
		}
		if _, err := os.Stat(env.root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancel created a library: %v", err)
		}
		if out.Len() != 0 || strings.Contains(stderr.String(), "Tab") || strings.Contains(stderr.String(), "\x1b") {
			t.Fatalf("non-TTY streams changed: stdout=%q stderr=%q", &out, &stderr)
		}
	}
	var out, stderr bytes.Buffer
	args := []string{"import", "--no-edit", "--all-contexts"}
	if code := Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\ny\n"), &out, &stderr); code != 0 || len(entries(t, env.store)) != 1 {
		t.Fatalf("line input did not import: code=%d stderr=%s", code, &stderr)
	}
}

func TestCLIUsesSharedLocalImportPathSlot(t *testing.T) {
	env := isolate(t)
	// 串行替换扫描器，保留两个生产入口各自获取补全器的路径。
	shared := presentation.LocalPathCompleter()
	original := *shared
	defer func() { *shared = original }()
	started, release, finished := make(chan string, 1), make(chan struct{}), make(chan struct{})
	*shared = *presentation.NewPathCompleter(func(_ context.Context, value string) presentation.PathCompletion {
		started <- value
		<-release
		return presentation.PathCompletion{Value: value}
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
	output, err := os.CreateTemp(env.home, "transcript-")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	c := console{in: bufio.NewReader(input), lang: locale.English}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if got, err := c.readLocalImportTerminal(ctx, input, int(output.Fd()), "Path:"); err != nil || got != "local" {
		t.Fatalf("CLI 输入被改变: %q, %v", got, err)
	}
	if data, err := os.ReadFile(output.Name()); err != nil || !bytes.Contains(data, []byte(busy)) {
		t.Fatalf("CLI 未报告扫描占用: %q, %v", data, err)
	}

}
